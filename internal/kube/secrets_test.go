package kube

import (
	"context"
	"errors"
	"testing"
	"time"

	authorizationv1 "k8s.io/api/authorization/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	ktesting "k8s.io/client-go/testing"
)

func TestRenderBootstrapSecret(t *testing.T) {
	tokenID := "abc" + "def"
	tokenSecret := "aaaaaaaaaaaaaaaa"

	token := RenderBootstrapSecretInput{
		TokenID:     tokenID,
		TokenSecret: tokenSecret,
		User:        "alice",
		Reason:      "initial-enrollment",
		ExtraGroups: []string{"system:bootstrappers:platform-users"},
		IssuedAt:    time.Date(2026, 4, 2, 12, 24, 56, 0, time.UTC),
		ExpiresAt:   time.Date(2026, 4, 2, 12, 34, 56, 0, time.UTC),
	}

	secret := RenderBootstrapSecret("kube-system", token)

	if secret.Name != "bootstrap-token-abcdef" {
		t.Fatalf("secret.Name = %q", secret.Name)
	}
	if secret.Namespace != "kube-system" {
		t.Fatalf("secret.Namespace = %q", secret.Namespace)
	}
	if secret.Type != bootstrapTokenSecretType {
		t.Fatalf("secret.Type = %q", secret.Type)
	}
	if secret.StringData["token-id"] != token.TokenID {
		t.Fatalf("token-id = %q", secret.StringData["token-id"])
	}
	if secret.StringData["token-secret"] != token.TokenSecret {
		t.Fatalf("token-secret = %q", secret.StringData["token-secret"])
	}
	if secret.StringData["auth-extra-groups"] != "system:bootstrappers:platform-users" {
		t.Fatalf("auth-extra-groups = %q", secret.StringData["auth-extra-groups"])
	}
	if _, ok := secret.StringData["usage-bootstrap-signing"]; ok {
		t.Fatal("usage-bootstrap-signing present, want omitted")
	}
	if secret.Annotations["issuer.myorg.io/expires-at"] != "2026-04-02T12:34:56Z" {
		t.Fatalf("expires-at annotation = %q", secret.Annotations["issuer.myorg.io/expires-at"])
	}
	if secret.Annotations["issuer.myorg.io/user"] != "alice" {
		t.Fatalf("user annotation = %q", secret.Annotations["issuer.myorg.io/user"])
	}
}

func TestSecretStoreReadyAllowsRequiredSecretVerbs(t *testing.T) {
	client := fake.NewSimpleClientset()
	seen := map[string]bool{}
	client.Fake.PrependReactor("create", "selfsubjectaccessreviews", func(action ktesting.Action) (bool, runtime.Object, error) {
		review := action.(ktesting.CreateAction).GetObject().(*authorizationv1.SelfSubjectAccessReview)
		seen[review.Spec.ResourceAttributes.Verb] = true
		review.Status.Allowed = true
		return true, review, nil
	})
	store := NewSecretStore(client, "kube-system")

	if err := store.Ready(context.Background()); err != nil {
		t.Fatalf("Ready() error = %v", err)
	}
	if !seen["create"] || !seen["delete"] {
		t.Fatalf("seen verbs = %v, want create and delete", seen)
	}
	if seen["get"] {
		t.Fatalf("seen verbs = %v, did not want get", seen)
	}
}

func TestSecretStoreReadyFailsWhenAccessDenied(t *testing.T) {
	client := fake.NewSimpleClientset()
	client.Fake.PrependReactor("create", "selfsubjectaccessreviews", func(action ktesting.Action) (bool, runtime.Object, error) {
		review := action.(ktesting.CreateAction).GetObject().(*authorizationv1.SelfSubjectAccessReview)
		review.Status.Allowed = false
		review.Status.Reason = "denied by test"
		return true, review, nil
	})
	store := NewSecretStore(client, "kube-system")

	if err := store.Ready(context.Background()); err == nil {
		t.Fatal("Ready() error = nil, want error")
	}
}

func TestSecretStoreReadyFailsWhenAPICheckFails(t *testing.T) {
	client := fake.NewSimpleClientset()
	client.Fake.PrependReactor("create", "selfsubjectaccessreviews", func(ktesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("api unavailable")
	})
	store := NewSecretStore(client, "kube-system")

	if err := store.Ready(context.Background()); err == nil {
		t.Fatal("Ready() error = nil, want error")
	}
}
