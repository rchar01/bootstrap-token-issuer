package realapi

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"codeberg.org/rch/bootstrap-token-issuer/internal/kube"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

func TestCreateResponseLossReportsUncertaintyAndPreservesSecret(t *testing.T) {
	if os.Getenv("REAL_KUBERNETES_TEST") != "1" {
		t.Skip("set REAL_KUBERNETES_TEST=1 to run against a disposable Kubernetes API")
	}
	namespace := envOrDefault("REAL_KUBERNETES_NAMESPACE", "bastion-system")
	name := temporaryName("uncertain-create")
	adminClient := realClient(t)
	t.Cleanup(func() { deleteIgnoringNotFound(t, adminClient, namespace, name) })

	config := realConfig(t)
	responseDropped := false
	config.WrapTransport = func(transport http.RoundTripper) http.RoundTripper {
		return roundTripperFunc(func(request *http.Request) (*http.Response, error) {
			response, err := transport.RoundTrip(request)
			if err != nil || request.Method != http.MethodPost || !strings.HasSuffix(request.URL.Path, "/secrets") {
				return response, err
			}
			_, _ = io.Copy(io.Discard, response.Body)
			_ = response.Body.Close()
			responseDropped = true
			return nil, errors.New("simulated lost create response")
		})
	}
	ambiguousClient, err := kubernetes.NewForConfig(config)
	if err != nil {
		t.Fatalf("create response-loss Kubernetes client: %v", err)
	}
	store := kube.NewSecretStore(ambiguousClient, namespace)

	_, err = store.CreateSecret(context.Background(), &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace}})
	if !errors.Is(err, kube.ErrSecretCreateOutcomeUncertain) {
		t.Fatalf("CreateSecret() error = %v, want uncertain outcome", err)
	}
	if !responseDropped {
		t.Fatal("test transport did not drop the committed create response")
	}
	if _, err := adminClient.CoreV1().Secrets(namespace).Get(context.Background(), name, metav1.GetOptions{}); err != nil {
		t.Fatalf("Secret was not preserved after create response loss: %v", err)
	}
}

// This verifies the low-level conditional-delete primitive. The current issue
// lifecycle has no deterministic post-create failure that invokes compensation.
func TestConditionalDeletePreservesChangedAndReplacementSecrets(t *testing.T) {
	if os.Getenv("REAL_KUBERNETES_TEST") != "1" {
		t.Skip("set REAL_KUBERNETES_TEST=1 to run against a disposable Kubernetes API")
	}
	client := realClient(t)
	namespace := envOrDefault("REAL_KUBERNETES_NAMESPACE", "bastion-system")

	t.Run("resource version changed", func(t *testing.T) {
		name := temporaryName("changed")
		store := kube.NewSecretStore(client, namespace)
		identity, err := store.CreateSecret(context.Background(), &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace}})
		if err != nil {
			t.Fatalf("create test Secret: %v", err)
		}
		t.Cleanup(func() { deleteIgnoringNotFound(t, client, namespace, name) })

		secret, err := client.CoreV1().Secrets(namespace).Get(context.Background(), name, metav1.GetOptions{})
		if err != nil {
			t.Fatalf("get test Secret: %v", err)
		}
		secret.Labels = map[string]string{"test-state": "changed"}
		if _, err := client.CoreV1().Secrets(namespace).Update(context.Background(), secret, metav1.UpdateOptions{}); err != nil {
			t.Fatalf("change test Secret: %v", err)
		}

		if err := store.DeleteSecretIfUnchanged(context.Background(), name, identity); err == nil || !apierrors.IsConflict(err) {
			t.Fatalf("stale resourceVersion delete error = %v, want conflict", err)
		}
		if _, err := client.CoreV1().Secrets(namespace).Get(context.Background(), name, metav1.GetOptions{}); err != nil {
			t.Fatalf("changed Secret was not preserved: %v", err)
		}
	})

	t.Run("uid replaced", func(t *testing.T) {
		name := temporaryName("replaced")
		store := kube.NewSecretStore(client, namespace)
		identity, err := store.CreateSecret(context.Background(), &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace}})
		if err != nil {
			t.Fatalf("create original test Secret: %v", err)
		}
		if err := client.CoreV1().Secrets(namespace).Delete(context.Background(), name, metav1.DeleteOptions{}); err != nil {
			t.Fatalf("delete original test Secret: %v", err)
		}
		if _, err := client.CoreV1().Secrets(namespace).Create(context.Background(), &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace}}, metav1.CreateOptions{}); err != nil {
			t.Fatalf("create replacement test Secret: %v", err)
		}
		t.Cleanup(func() { deleteIgnoringNotFound(t, client, namespace, name) })

		if err := store.DeleteSecretIfUnchanged(context.Background(), name, identity); err == nil || !apierrors.IsConflict(err) {
			t.Fatalf("stale UID delete error = %v, want conflict", err)
		}
		if _, err := client.CoreV1().Secrets(namespace).Get(context.Background(), name, metav1.GetOptions{}); err != nil {
			t.Fatalf("replacement Secret was not preserved: %v", err)
		}
	})
}

func realClient(t *testing.T) kubernetes.Interface {
	t.Helper()
	client, err := kubernetes.NewForConfig(realConfig(t))
	if err != nil {
		t.Fatalf("create Kubernetes client: %v", err)
	}
	return client
}

func realConfig(t *testing.T) *rest.Config {
	t.Helper()
	rules := &clientcmd.ClientConfigLoadingRules{ExplicitPath: os.Getenv("KUBECONFIG")}
	overrides := &clientcmd.ConfigOverrides{CurrentContext: os.Getenv("KUBE_CONTEXT")}
	config, err := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(rules, overrides).ClientConfig()
	if err != nil {
		t.Fatalf("load disposable Kubernetes config: %v", err)
	}
	return config
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func temporaryName(suffix string) string {
	return fmt.Sprintf("issuer-compensation-%s-%d", suffix, time.Now().UnixNano())
}

func deleteIgnoringNotFound(t *testing.T, client kubernetes.Interface, namespace, name string) {
	t.Helper()
	err := client.CoreV1().Secrets(namespace).Delete(context.Background(), name, metav1.DeleteOptions{})
	if err != nil && !apierrors.IsNotFound(err) {
		t.Errorf("cleanup test Secret: %v", err)
	}
}

func envOrDefault(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
