package integration

import (
	"context"
	"testing"
	"time"

	"codeberg.org/rch/bootstrap-token-issuer/internal/kube"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/client-go/kubernetes/fake"
)

func TestSecretStoreCreateDelete(t *testing.T) {
	client := fake.NewSimpleClientset()
	store := kube.NewSecretStore(client, "kube-system")
	tokenID := "abc" + "def"
	tokenSecret := "aaaaaaaaaaaaaaaa"
	token := kube.RenderBootstrapSecretInput{
		TokenID:     tokenID,
		TokenSecret: tokenSecret,
		User:        "alice",
		Reason:      "initial-enrollment",
		IssuedAt:    time.Date(2026, 4, 2, 12, 24, 56, 0, time.UTC),
		ExpiresAt:   time.Date(2026, 4, 2, 12, 34, 56, 0, time.UTC),
	}

	secret := kube.RenderBootstrapSecret("kube-system", token)
	if _, err := store.CreateSecret(context.Background(), secret); err != nil {
		t.Fatalf("CreateSecret() error = %v", err)
	}

	deleted, err := store.DeleteSecret(context.Background(), secret.Name)
	if err != nil {
		t.Fatalf("DeleteSecret() error = %v", err)
	}
	if !deleted {
		t.Fatal("DeleteSecret() deleted = false, want true")
	}
}

func TestSecretStoreRejectsNilSecret(t *testing.T) {
	client := fake.NewSimpleClientset(&corev1.Namespace{})
	store := kube.NewSecretStore(client, "kube-system")

	_, err := store.CreateSecret(context.Background(), nil)
	if err == nil {
		t.Fatal("CreateSecret() error = nil, want error")
	}
}
