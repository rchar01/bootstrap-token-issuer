package issuer

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"codeberg.org/rch/bootstrap-token-issuer/internal/kube"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

type fakeSecretStore struct {
	mu           sync.Mutex
	created      []*corev1.Secret
	deleted      map[string]bool
	createErrors []error
	deleteErr    error
}

func (f *fakeSecretStore) CreateSecret(_ context.Context, secret *corev1.Secret) (kube.SecretIdentity, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.createErrors) > 0 {
		err := f.createErrors[0]
		f.createErrors = f.createErrors[1:]
		if err != nil {
			return kube.SecretIdentity{}, err
		}
	}
	f.created = append(f.created, secret)
	return kube.SecretIdentity{UID: "test-uid", ResourceVersion: "1"}, nil
}

func (f *fakeSecretStore) DeleteSecret(_ context.Context, name string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.deleteErr != nil {
		return false, f.deleteErr
	}
	if f.deleted == nil {
		f.deleted = map[string]bool{}
	}
	deleted := f.deleted[name]
	return deleted, nil
}

func (f *fakeSecretStore) createdCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.created)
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
		t.Fatal("issue response returned an unexpected token ID")
	}
	if len(store.created) != 1 {
		t.Fatalf("created secrets = %d, want 1", len(store.created))
	}
	if store.created[0].Name != "bootstrap-token-"+tokenID {
		t.Fatal("issued Secret has an unexpected name")
	}
	if got := store.created[0].StringData["token-secret"]; got != tokenSecret {
		t.Fatal("issued Secret has an unexpected token secret")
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

func TestIssuePreparedFailureDoesNotCreateSecret(t *testing.T) {
	store := &fakeSecretStore{}
	service := testIssuer(store, []string{"abcdef", "aaaaaaaaaaaaaaaa"})
	credential := "abcdef." + strings.Repeat("a", 16)

	_, err := service.IssuePrepared(context.Background(), IssueRequest{User: "alice", Reason: "initial-enrollment"}, func(IssueResponse) ([]byte, error) {
		return nil, errors.New(credential)
	})
	if err == nil || err.Error() != "prepare issue response" {
		t.Fatalf("IssuePrepared() error = %v, want sanitized preparation error", err)
	}
	if store.createdCount() != 0 {
		t.Fatal("response preparation failure created a bootstrap token Secret")
	}
	if strings.Contains(err.Error(), credential) {
		t.Fatal("IssuePrepared() exposed credential through error")
	}
}

func TestKubeconfigRenderFailureDoesNotCreateSecret(t *testing.T) {
	store := &fakeSecretStore{}
	service := testIssuer(store, []string{"abcdef", "aaaaaaaaaaaaaaaa"})
	service.BootstrapConfig.CADataPEM = nil

	if _, err := service.Issue(context.Background(), IssueRequest{User: "alice", Reason: "initial-enrollment"}); err == nil {
		t.Fatal("Issue() error = nil, want kubeconfig render error")
	}
	if store.createdCount() != 0 {
		t.Fatal("kubeconfig render failure created a bootstrap token Secret")
	}
}

func TestConcurrentIssueRetriesAtomicInitialCollision(t *testing.T) {
	client := fake.NewSimpleClientset()
	store := kube.NewSecretStore(client, "kube-system")
	services := []Issuer{
		testIssuer(store, []string{"aaaaaa", "aaaaaaaaaaaaaaaa", "bbbbbb", "bbbbbbbbbbbbbbbb"}),
		testIssuer(store, []string{"aaaaaa", "cccccccccccccccc", "cccccc", "dddddddddddddddd"}),
	}

	start := make(chan struct{})
	responses := make(chan IssueResponse, len(services))
	errorsCh := make(chan error, len(services))
	for idx := range services {
		service := services[idx]
		go func() {
			<-start
			resp, err := service.Issue(context.Background(), IssueRequest{User: "alice", Reason: "initial-enrollment"})
			responses <- resp
			errorsCh <- err
		}()
	}
	close(start)

	for range services {
		if err := <-errorsCh; err != nil {
			t.Fatalf("concurrent Issue() error = %v", err)
		}
	}
	first := <-responses
	second := <-responses
	if first.TokenID == second.TokenID {
		t.Fatal("concurrent Issue() responses used the same token ID")
	}
	secrets, err := client.CoreV1().Secrets("kube-system").List(context.Background(), metav1.ListOptions{})
	if err != nil {
		t.Fatalf("list Secrets: %v", err)
	}
	if len(secrets.Items) != 2 {
		t.Fatalf("Secrets = %d, want 2", len(secrets.Items))
	}
}

func TestConcurrentRevokeGuaranteesFinalAbsence(t *testing.T) {
	client := fake.NewSimpleClientset(&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "bootstrap-token-abcdef", Namespace: "kube-system"}})
	service := Issuer{Store: kube.NewSecretStore(client, "kube-system")}
	start := make(chan struct{})
	errorsCh := make(chan error, 2)
	for range 2 {
		go func() {
			<-start
			_, err := service.Revoke(context.Background(), RevokeRequest{TokenID: "abcdef"})
			errorsCh <- err
		}()
	}
	close(start)
	for range 2 {
		if err := <-errorsCh; err != nil {
			t.Fatalf("concurrent Revoke() error = %v", err)
		}
	}
	secrets, err := client.CoreV1().Secrets("kube-system").List(context.Background(), metav1.ListOptions{})
	if err != nil {
		t.Fatalf("list Secrets: %v", err)
	}
	if len(secrets.Items) != 0 {
		t.Fatal("bootstrap token Secret remains after concurrent revoke")
	}
}

func testIssuer(store SecretStore, generated []string) Issuer {
	var mu sync.Mutex
	return Issuer{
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
			mu.Lock()
			defer mu.Unlock()
			value := generated[0]
			generated = generated[1:]
			return value, nil
		},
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
		t.Fatal("collision retry returned an unexpected token ID")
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
		t.Fatal("issue response returned an unexpected token ID")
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
