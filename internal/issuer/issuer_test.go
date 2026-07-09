package issuer

import (
	"context"
	"errors"
	"regexp"
	"testing"
	"time"

	"codeberg.org/rch/bootstrap-token-issuer/internal/kube"
	corev1 "k8s.io/api/core/v1"
)

type fakeSecretStore struct {
	created      []*corev1.Secret
	deleted      map[string]bool
	createErrors []error
	deleteErr    error
}

func (f *fakeSecretStore) CreateSecret(_ context.Context, secret *corev1.Secret) error {
	if len(f.createErrors) > 0 {
		err := f.createErrors[0]
		f.createErrors = f.createErrors[1:]
		if err != nil {
			return err
		}
	}
	f.created = append(f.created, secret)
	return nil
}

func (f *fakeSecretStore) DeleteSecret(_ context.Context, name string) (bool, error) {
	if f.deleteErr != nil {
		return false, f.deleteErr
	}
	if f.deleted == nil {
		f.deleted = map[string]bool{}
	}
	deleted := f.deleted[name]
	return deleted, nil
}

func TestIssueCreatesBootstrapSecret(t *testing.T) {
	store := &fakeSecretStore{}
	tokenID := "abc" + "def"
	tokenSecret := "aaaaaaaaaaaaaaaa"
	genValues := []string{tokenID, tokenSecret}
	issuer := Issuer{
		Namespace:         "kube-system",
		Store:             store,
		MinTTLSeconds:     60,
		DefaultTTLSeconds: 600,
		MaxTTLSeconds:     3600,
		BootstrapConfig: BootstrapKubeconfig{
			APIServer:   "https://10.0.0.1:6443",
			ClusterName: "kubernetes",
			CADataPEM:   []byte("ca-data"),
		},
		Now: func() time.Time {
			return time.Date(2026, 4, 2, 12, 24, 56, 0, time.UTC)
		},
		GenerateString: func(_ int) (string, error) {
			value := genValues[0]
			genValues = genValues[1:]
			return value, nil
		},
	}

	resp, err := issuer.Issue(context.Background(), IssueRequest{
		User:       "alice",
		Reason:     "initial-enrollment",
		TTLSeconds: 600,
	})
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}
	if resp.TokenID != tokenID {
		t.Fatalf("resp.TokenID = %q", resp.TokenID)
	}
	if len(store.created) != 1 {
		t.Fatalf("created secrets = %d, want 1", len(store.created))
	}
	if store.created[0].Name != "bootstrap-token-"+tokenID {
		t.Fatalf("secret name = %q", store.created[0].Name)
	}
	if got := store.created[0].StringData["token-secret"]; got != tokenSecret {
		t.Fatalf("token-secret = %q", got)
	}
	if got := store.created[0].StringData["auth-extra-groups"]; got != bastionBootstrapGroup {
		t.Fatalf("auth-extra-groups = %q, want %q", got, bastionBootstrapGroup)
	}
	if resp.BootstrapKubeconfig == "" {
		t.Fatal("BootstrapKubeconfig = empty")
	}
	if !regexp.MustCompile(`[a-z0-9]{6}\.[a-z0-9]{16}`).MatchString(resp.BootstrapKubeconfig) {
		t.Fatal("BootstrapKubeconfig missing Kubernetes-format bootstrap token")
	}
}

func TestIssueRejectsInvalidReason(t *testing.T) {
	issuer := Issuer{
		Namespace:         "kube-system",
		Store:             &fakeSecretStore{},
		MinTTLSeconds:     60,
		DefaultTTLSeconds: 600,
		MaxTTLSeconds:     3600,
		BootstrapConfig: BootstrapKubeconfig{
			APIServer:   "https://10.0.0.1:6443",
			ClusterName: "kubernetes",
			CADataPEM:   []byte("ca-data"),
		},
	}

	_, err := issuer.Issue(context.Background(), IssueRequest{
		User:       "alice",
		Reason:     "unknown",
		TTLSeconds: 600,
	})
	if err == nil {
		t.Fatal("Issue() error = nil, want error")
	}
}

func TestIssueRetriesOnTokenIDCollision(t *testing.T) {
	store := &fakeSecretStore{createErrors: []error{kube.ErrSecretAlreadyExists}}
	firstTokenID := "abc" + "def"
	firstTokenSecret := "aaaaaaaaaaaaaaaa"
	secondTokenID := "ghi" + "jkl"
	secondTokenSecret := "bbbbbbbbbbbbbbbb"
	genValues := []string{firstTokenID, firstTokenSecret, secondTokenID, secondTokenSecret}
	issuer := Issuer{
		Namespace:         "kube-system",
		Store:             store,
		MinTTLSeconds:     60,
		DefaultTTLSeconds: 600,
		MaxTTLSeconds:     3600,
		BootstrapConfig: BootstrapKubeconfig{
			APIServer:   "https://10.0.0.1:6443",
			ClusterName: "kubernetes",
			CADataPEM:   []byte("ca-data"),
		},
		GenerateString: func(_ int) (string, error) {
			value := genValues[0]
			genValues = genValues[1:]
			return value, nil
		},
	}

	resp, err := issuer.Issue(context.Background(), IssueRequest{User: "alice", Reason: "initial-enrollment"})
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}
	if resp.TokenID != secondTokenID {
		t.Fatalf("resp.TokenID = %q, want %s", resp.TokenID, secondTokenID)
	}
	if len(store.created) != 1 {
		t.Fatalf("created secrets = %d, want 1", len(store.created))
	}
}

func TestRandomStringLength(t *testing.T) {
	value, err := randomString(16)
	if err != nil {
		t.Fatalf("randomString() error = %v", err)
	}
	if len(value) != 16 {
		t.Fatalf("len(randomString()) = %d, want 16", len(value))
	}
}

func TestGenerateStringPropagatesError(t *testing.T) {
	issuer := Issuer{
		Namespace:         "kube-system",
		Store:             &fakeSecretStore{},
		MinTTLSeconds:     60,
		DefaultTTLSeconds: 600,
		MaxTTLSeconds:     3600,
		BootstrapConfig: BootstrapKubeconfig{
			APIServer:   "https://10.0.0.1:6443",
			ClusterName: "kubernetes",
			CADataPEM:   []byte("ca-data"),
		},
		GenerateString: func(_ int) (string, error) {
			return "", errors.New("boom")
		},
	}

	_, err := issuer.Issue(context.Background(), IssueRequest{User: "alice", Reason: "initial-enrollment"})
	if err == nil || err.Error() != "boom" {
		t.Fatalf("Issue() error = %v, want boom", err)
	}
}

func TestIssueUsesKubernetesTokenLengths(t *testing.T) {
	store := &fakeSecretStore{}
	lengths := []int{}
	tokenID := "abc" + "def"
	tokenSecret := "aaaaaaaaaaaaaaaa"
	values := []string{tokenID, tokenSecret}
	issuer := Issuer{
		Namespace:         "kube-system",
		Store:             store,
		MinTTLSeconds:     60,
		DefaultTTLSeconds: 600,
		MaxTTLSeconds:     3600,
		BootstrapConfig: BootstrapKubeconfig{
			APIServer:   "https://10.0.0.1:6443",
			ClusterName: "kubernetes",
			CADataPEM:   []byte("ca-data"),
		},
		GenerateString: func(length int) (string, error) {
			lengths = append(lengths, length)
			value := values[0]
			values = values[1:]
			return value, nil
		},
	}

	resp, err := issuer.Issue(context.Background(), IssueRequest{User: "alice", Reason: "initial-enrollment"})
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}
	if resp.TokenID != tokenID {
		t.Fatalf("resp.TokenID = %q", resp.TokenID)
	}
	if len(lengths) != 2 || lengths[0] != 6 || lengths[1] != 16 {
		t.Fatalf("lengths = %v, want [6 16]", lengths)
	}
}

func TestIssueUsesDefaultTTLWhenRequestTTLIsZero(t *testing.T) {
	store := &fakeSecretStore{}
	tokenID := "abc" + "def"
	tokenSecret := "aaaaaaaaaaaaaaaa"
	genValues := []string{tokenID, tokenSecret}
	issuer := Issuer{
		Namespace:         "kube-system",
		Store:             store,
		MinTTLSeconds:     60,
		DefaultTTLSeconds: 600,
		MaxTTLSeconds:     3600,
		BootstrapConfig: BootstrapKubeconfig{
			APIServer:   "https://10.0.0.1:6443",
			ClusterName: "kubernetes",
			CADataPEM:   []byte("ca-data"),
		},
		Now: func() time.Time {
			return time.Date(2026, 4, 2, 12, 24, 56, 0, time.UTC)
		},
		GenerateString: func(_ int) (string, error) {
			value := genValues[0]
			genValues = genValues[1:]
			return value, nil
		},
	}

	resp, err := issuer.Issue(context.Background(), IssueRequest{User: "alice", Reason: "initial-enrollment"})
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}
	if got, want := resp.ExpiresAt, time.Date(2026, 4, 2, 12, 34, 56, 0, time.UTC); !got.Equal(want) {
		t.Fatalf("resp.ExpiresAt = %v, want %v", got, want)
	}
}

func TestIssueRejectsTTLBelowMinimum(t *testing.T) {
	issuer := Issuer{
		Namespace:         "kube-system",
		Store:             &fakeSecretStore{},
		MinTTLSeconds:     60,
		DefaultTTLSeconds: 600,
		MaxTTLSeconds:     3600,
		BootstrapConfig: BootstrapKubeconfig{
			APIServer:   "https://10.0.0.1:6443",
			ClusterName: "kubernetes",
			CADataPEM:   []byte("ca-data"),
		},
	}

	_, err := issuer.Issue(context.Background(), IssueRequest{User: "alice", Reason: "initial-enrollment", TTLSeconds: 59})
	if err == nil {
		t.Fatal("Issue() error = nil, want error")
	}
}

func TestIssueRejectsTTLAboveMaximum(t *testing.T) {
	issuer := Issuer{
		Namespace:         "kube-system",
		Store:             &fakeSecretStore{},
		MinTTLSeconds:     60,
		DefaultTTLSeconds: 600,
		MaxTTLSeconds:     3600,
		BootstrapConfig: BootstrapKubeconfig{
			APIServer:   "https://10.0.0.1:6443",
			ClusterName: "kubernetes",
			CADataPEM:   []byte("ca-data"),
		},
	}

	_, err := issuer.Issue(context.Background(), IssueRequest{User: "alice", Reason: "initial-enrollment", TTLSeconds: 3601})
	if err == nil {
		t.Fatal("Issue() error = nil, want error")
	}
}

func TestIssueReturnsConflictAfterCollisionExhaustion(t *testing.T) {
	store := &fakeSecretStore{createErrors: []error{kube.ErrSecretAlreadyExists, kube.ErrSecretAlreadyExists, kube.ErrSecretAlreadyExists, kube.ErrSecretAlreadyExists, kube.ErrSecretAlreadyExists}}
	tokenID := "abc" + "def"
	tokenSecret := "aaaaaaaaaaaaaaaa"
	issuer := Issuer{
		Namespace:         "kube-system",
		Store:             store,
		MinTTLSeconds:     60,
		DefaultTTLSeconds: 600,
		MaxTTLSeconds:     3600,
		BootstrapConfig: BootstrapKubeconfig{
			APIServer:   "https://10.0.0.1:6443",
			ClusterName: "kubernetes",
			CADataPEM:   []byte("ca-data"),
		},
		GenerateString: func(length int) (string, error) {
			if length == 6 {
				return tokenID, nil
			}
			return tokenSecret, nil
		},
	}

	_, err := issuer.Issue(context.Background(), IssueRequest{User: "alice", Reason: "initial-enrollment"})
	if err == nil {
		t.Fatal("Issue() error = nil, want error")
	}
	serviceErr, ok := err.(*Error)
	if !ok {
		t.Fatalf("Issue() error type = %T, want *Error", err)
	}
	if serviceErr.Code != ErrorCodeConflict {
		t.Fatalf("Issue() error code = %q, want %q", serviceErr.Code, ErrorCodeConflict)
	}
}
