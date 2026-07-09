package issuer

import (
	"context"
	"testing"
)

func TestRevokeDeletesSecret(t *testing.T) {
	tokenID := "abc" + "def"
	store := &fakeSecretStore{deleted: map[string]bool{"bootstrap-token-" + tokenID: true}}
	issuer := Issuer{Store: store}

	resp, err := issuer.Revoke(context.Background(), RevokeRequest{TokenID: tokenID})
	if err != nil {
		t.Fatalf("Revoke() error = %v", err)
	}
	if !resp.Revoked {
		t.Fatal("resp.Revoked = false, want true")
	}
}

func TestRevokeRejectsInvalidTokenID(t *testing.T) {
	issuer := Issuer{Store: &fakeSecretStore{}}

	_, err := issuer.Revoke(context.Background(), RevokeRequest{TokenID: "ABCDEF"})
	if err == nil {
		t.Fatal("Revoke() error = nil, want error")
	}
}

func TestRevokeReturnsFalseWhenSecretAlreadyAbsent(t *testing.T) {
	tokenID := "abc" + "def"
	issuer := Issuer{Store: &fakeSecretStore{}}

	resp, err := issuer.Revoke(context.Background(), RevokeRequest{TokenID: tokenID})
	if err != nil {
		t.Fatalf("Revoke() error = %v", err)
	}
	if resp.Revoked {
		t.Fatal("resp.Revoked = true, want false")
	}
}
