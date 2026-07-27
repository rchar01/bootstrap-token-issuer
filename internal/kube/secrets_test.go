package kube

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	authorizationv1 "k8s.io/api/authorization/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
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
		t.Fatal("rendered Secret has an unexpected name")
	}
	if secret.Namespace != "kube-system" {
		t.Fatalf("secret.Namespace = %q", secret.Namespace)
	}
	if secret.Type != bootstrapTokenSecretType {
		t.Fatalf("secret.Type = %q", secret.Type)
	}
	if secret.StringData["token-id"] != token.TokenID {
		t.Fatal("rendered Secret has an unexpected token ID")
	}
	if secret.StringData["token-secret"] != token.TokenSecret {
		t.Fatal("rendered Secret has an unexpected token secret")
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

func TestSecretStoreReturnsCreatedIdentity(t *testing.T) {
	client := fake.NewSimpleClientset()
	client.Fake.PrependReactor("create", "secrets", func(action ktesting.Action) (bool, runtime.Object, error) {
		secret := action.(ktesting.CreateAction).GetObject().(*corev1.Secret).DeepCopy()
		secret.UID = types.UID("created-uid")
		secret.ResourceVersion = "7"
		return true, secret, nil
	})
	store := NewSecretStore(client, "kube-system")

	identity, err := store.CreateSecret(context.Background(), &corev1.Secret{})
	if err != nil {
		t.Fatalf("CreateSecret() error = %v", err)
	}
	if identity.UID != "created-uid" || identity.ResourceVersion != "7" {
		t.Fatalf("CreateSecret() identity = %#v", identity)
	}
}

func TestCreateSecretClassifiesTransportFailureAsUncertain(t *testing.T) {
	client := fake.NewSimpleClientset()
	client.Fake.PrependReactor("create", "secrets", func(ktesting.Action) (bool, runtime.Object, error) {
		return true, nil, context.DeadlineExceeded
	})
	store := NewSecretStore(client, "kube-system")

	_, err := store.CreateSecret(context.Background(), &corev1.Secret{})
	if !errors.Is(err, ErrSecretCreateOutcomeUncertain) {
		t.Fatalf("CreateSecret() error = %v, want uncertain outcome", err)
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("uncertain create error did not preserve its machine-inspectable cause")
	}
	if err.Error() != ErrSecretCreateOutcomeUncertain.Error() {
		t.Fatal("uncertain create error exposed its underlying transport failure")
	}
}

func TestCreateSecretKeepsExplicitAPIRejectionDefinitive(t *testing.T) {
	client := fake.NewSimpleClientset()
	client.Fake.PrependReactor("create", "secrets", func(ktesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewForbidden(schema.GroupResource{Resource: "secrets"}, "candidate", errors.New("denied"))
	})
	store := NewSecretStore(client, "kube-system")

	_, err := store.CreateSecret(context.Background(), &corev1.Secret{})
	if err == nil || !apierrors.IsForbidden(err) {
		t.Fatal("CreateSecret() did not preserve a definitive API rejection")
	}
	if errors.Is(err, ErrSecretCreateOutcomeUncertain) {
		t.Fatal("CreateSecret() classified a definitive API rejection as uncertain")
	}
}

func TestDeleteSecretIfUnchangedUsesBothPreconditions(t *testing.T) {
	client := fake.NewSimpleClientset()
	client.Fake.PrependReactor("delete", "secrets", func(action ktesting.Action) (bool, runtime.Object, error) {
		options := action.(ktesting.DeleteAction).GetDeleteOptions()
		if options.Preconditions == nil || options.Preconditions.UID == nil || *options.Preconditions.UID != "created-uid" {
			t.Fatal("conditional delete missing UID precondition")
		}
		if options.Preconditions.ResourceVersion == nil || *options.Preconditions.ResourceVersion != "7" {
			t.Fatal("conditional delete missing resourceVersion precondition")
		}
		return true, nil, nil
	})
	store := NewSecretStore(client, "kube-system")

	if err := store.DeleteSecretIfUnchanged(context.Background(), "temporary-secret", SecretIdentity{UID: "created-uid", ResourceVersion: "7"}); err != nil {
		t.Fatalf("DeleteSecretIfUnchanged() error = %v", err)
	}
}

func TestDeleteSecretIfUnchangedRejectsMissingIdentity(t *testing.T) {
	store := NewSecretStore(fake.NewSimpleClientset(), "kube-system")
	if err := store.DeleteSecretIfUnchanged(context.Background(), "temporary-secret", SecretIdentity{}); err == nil {
		t.Fatal("DeleteSecretIfUnchanged() error = nil, want error")
	}
}

func TestDeleteSecretIfUnchangedReturnsCleanupFailure(t *testing.T) {
	credential := "abcdef.aaaaaaaaaaaaaaaa"
	cleanupErr := errors.New(credential)
	client := fake.NewSimpleClientset()
	client.Fake.PrependReactor("delete", "secrets", func(ktesting.Action) (bool, runtime.Object, error) {
		return true, nil, cleanupErr
	})
	store := NewSecretStore(client, "kube-system")

	err := store.DeleteSecretIfUnchanged(context.Background(), "temporary-secret", SecretIdentity{UID: "created-uid", ResourceVersion: "7"})
	if !errors.Is(err, cleanupErr) {
		t.Fatalf("DeleteSecretIfUnchanged() error = %v, want observable cleanup failure", err)
	}
	if strings.Contains(err.Error(), credential) {
		t.Fatal("conditional cleanup error exposed credential material")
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
