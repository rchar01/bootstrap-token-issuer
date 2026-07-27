package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"codeberg.org/rch/bootstrap-token-issuer/internal/api"
	"codeberg.org/rch/bootstrap-token-issuer/internal/audit"
	"codeberg.org/rch/bootstrap-token-issuer/internal/issuer"
	"codeberg.org/rch/bootstrap-token-issuer/internal/kube"
	"codeberg.org/rch/bootstrap-token-issuer/internal/observability"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

type appFakeIssuer struct{}

func (appFakeIssuer) IssueToken(context.Context, api.IssueBootstrapTokenRequest) ([]byte, error) {
	return []byte(`{"tokenId":"redacted","expiresAt":"2026-04-02T12:34:56Z","bootstrapKubeconfig":"redacted"}`), nil
}

func (appFakeIssuer) RevokeToken(context.Context, api.RevokeBootstrapTokenRequest) (api.RevokeBootstrapTokenResponse, error) {
	return api.RevokeBootstrapTokenResponse{Revoked: true}, nil
}

type appReady struct{}

func (appReady) Ready(context.Context) error { return nil }

func TestListenerRoutesAreSeparated(t *testing.T) {
	metrics := observability.NewMetrics()
	handlers := api.Handlers{Issuer: appFakeIssuer{}, Ready: appReady{}}
	apiHandler := newAPIMux(handlers, nil, metrics)
	metricsHandler := newMetricsMux(metrics)

	assertStatus(t, apiHandler, http.MethodGet, "/healthz", nil, http.StatusOK)
	assertStatus(t, apiHandler, http.MethodGet, "/readyz", nil, http.StatusOK)
	assertStatus(t, apiHandler, http.MethodGet, "/metrics", nil, http.StatusNotFound)

	assertStatus(t, metricsHandler, http.MethodGet, "/metrics", nil, http.StatusOK)
	for _, path := range []string{"/healthz", "/readyz", "/v1/bootstrap-token/issue", "/v1/bootstrap-token/revoke"} {
		assertStatus(t, metricsHandler, http.MethodGet, path, nil, http.StatusNotFound)
	}
}

func TestMetricsListenerServesAPIRegistry(t *testing.T) {
	metrics := observability.NewMetrics()
	handlers := api.Handlers{Issuer: appFakeIssuer{}, Ready: appReady{}}
	apiHandler := newAPIMux(handlers, nil, metrics)
	assertStatus(t, apiHandler, http.MethodPost, "/v1/bootstrap-token/revoke", strings.NewReader(`{"tokenId":"abcdef"}`), http.StatusOK)

	response := httptest.NewRecorder()
	newMetricsMux(metrics).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if !strings.Contains(response.Body.String(), `route="/v1/bootstrap-token/revoke"`) {
		t.Fatal("metrics listener did not expose API middleware observation")
	}
}

func TestServeHTTPRejectsEitherListenerStartupFailure(t *testing.T) {
	for _, failed := range []string{"api", "metrics"} {
		t.Run(failed, func(t *testing.T) {
			occupied, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatalf("reserve address: %v", err)
			}
			defer occupied.Close()

			apiAddress := unusedAddress(t)
			metricsAddress := unusedAddress(t)
			if failed == "api" {
				apiAddress = occupied.Addr().String()
			} else {
				metricsAddress = occupied.Addr().String()
			}
			servers := []httpServer{
				{name: "api", server: newHTTPServer(apiAddress, http.NotFoundHandler())},
				{name: "metrics", server: newHTTPServer(metricsAddress, http.NotFoundHandler())},
			}

			err = serveHTTP(context.Background(), nil, servers)
			if err == nil || !strings.Contains(err.Error(), "listen on "+failed+" address") {
				t.Fatalf("serveHTTP() error = %v, want %s listener error", err, failed)
			}
			if failed == "metrics" {
				connection, dialErr := net.DialTimeout("tcp", apiAddress, 100*time.Millisecond)
				if dialErr == nil {
					connection.Close()
					t.Fatal("API listener remained available after metrics bind failure")
				}
			}
		})
	}
}

func TestServeHTTPMetricsDisabledAndGracefulShutdown(t *testing.T) {
	address := unusedAddress(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- serveHTTP(ctx, nil, []httpServer{{name: "api", server: newHTTPServer(address, http.NotFoundHandler())}})
	}()

	waitForHTTP(t, "http://"+address)
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("serveHTTP() error = %v", err)
	}
	if connection, err := net.DialTimeout("tcp", address, 100*time.Millisecond); err == nil {
		connection.Close()
		t.Fatal("API listener remained open after graceful shutdown")
	}
}

func TestServeHTTPGracefullyShutsDownBothListeners(t *testing.T) {
	apiAddress := unusedAddress(t)
	metricsAddress := unusedAddress(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- serveHTTP(ctx, nil, []httpServer{
			{name: "api", server: newHTTPServer(apiAddress, http.NotFoundHandler())},
			{name: "metrics", server: newHTTPServer(metricsAddress, http.NotFoundHandler())},
		})
	}()

	waitForHTTP(t, "http://"+apiAddress)
	waitForHTTP(t, "http://"+metricsAddress)
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("serveHTTP() error = %v", err)
	}
	for _, address := range []string{apiAddress, metricsAddress} {
		if connection, err := net.DialTimeout("tcp", address, 100*time.Millisecond); err == nil {
			connection.Close()
			t.Fatalf("listener %s remained open after graceful shutdown", address)
		}
	}
}

func TestServeHTTPCoordinatesPostStartListenerFailures(t *testing.T) {
	for _, failed := range []int{0, 1} {
		failed := failed
		t.Run([]string{"api", "metrics"}[failed], func(t *testing.T) {
			listeners := make([]net.Listener, 2)
			servers := []httpServer{
				{name: "api", server: newHTTPServer("", http.NotFoundHandler())},
				{name: "metrics", server: newHTTPServer("", http.NotFoundHandler())},
			}
			for idx := range listeners {
				listener, err := net.Listen("tcp", "127.0.0.1:0")
				if err != nil {
					t.Fatalf("create listener: %v", err)
				}
				listeners[idx] = listener
				defer listener.Close()
			}

			done := make(chan error, 1)
			go func() {
				done <- serveHTTPListeners(context.Background(), nil, servers, listeners)
			}()
			for _, listener := range listeners {
				waitForHTTP(t, "http://"+listener.Addr().String())
			}
			if err := listeners[failed].Close(); err != nil {
				t.Fatalf("fail listener: %v", err)
			}

			select {
			case err := <-done:
				if err == nil || !strings.Contains(err.Error(), "serve "+servers[failed].name+" listener") {
					t.Fatalf("serveHTTPListeners() error = %v, want failed listener", err)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("post-start listener failure did not terminate the server set")
			}
			other := 1 - failed
			if connection, err := net.DialTimeout("tcp", listeners[other].Addr().String(), 100*time.Millisecond); err == nil {
				connection.Close()
				t.Fatal("peer listener remained open after post-start Serve failure")
			}
		})
	}
}

type recordingStore struct {
	mu      sync.Mutex
	created int
	deleted int
}

func (s *recordingStore) CreateSecret(context.Context, *corev1.Secret) (kube.SecretIdentity, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.created++
	return kube.SecretIdentity{UID: "created-uid", ResourceVersion: "1"}, nil
}

func (s *recordingStore) DeleteSecret(context.Context, string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deleted++
	return true, nil
}

type failingResponseWriter struct {
	header http.Header
}

func (w *failingResponseWriter) Header() http.Header { return w.header }
func (*failingResponseWriter) WriteHeader(int)       {}
func (*failingResponseWriter) Write([]byte) (int, error) {
	return 0, errors.New("client disconnected")
}

func TestIssueResponseWriteFailureRetainsCredential(t *testing.T) {
	store := &recordingStore{}
	generated := []string{"abcdef", "aaaaaaaaaaaaaaaa"}
	service := issuer.Issuer{
		Store:             store,
		MinTTLSeconds:     60,
		DefaultTTLSeconds: 600,
		MaxTTLSeconds:     3600,
		BootstrapConfig: issuer.BootstrapKubeconfig{
			APIServer:   "https://10.0.0.1:6443",
			ClusterName: "kubernetes",
			CADataPEM:   []byte("ca-data"),
		},
		GenerateString: func(int) (string, error) {
			value := generated[0]
			generated = generated[1:]
			return value, nil
		},
	}
	handlers := api.Handlers{Issuer: tokenIssuerAdapter{issuer: service}}
	request := httptest.NewRequest(http.MethodPost, "/v1/bootstrap-token/issue", strings.NewReader(`{"user":"alice","reason":"initial-enrollment","ttlSeconds":600}`))

	handlers.IssueBootstrapToken(&failingResponseWriter{header: make(http.Header)}, request)

	store.mu.Lock()
	defer store.mu.Unlock()
	if store.created != 1 {
		t.Fatalf("created Secrets = %d, want credential retained after ambiguous write", store.created)
	}
	if store.deleted != 0 {
		t.Fatal("ambiguous response write triggered credential deletion")
	}
}

func TestIssueLifecycleReportsUncertainCreateAfterLostAPIResponse(t *testing.T) {
	var state struct {
		sync.Mutex
		creates  int
		deletes  int
		accepted bool
	}
	kubeAPI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		state.Lock()
		defer state.Unlock()
		switch r.Method {
		case http.MethodPost:
			state.creates++
			if _, err := io.Copy(io.Discard, r.Body); err != nil {
				return
			}
			state.accepted = true
			hijacker, ok := w.(http.Hijacker)
			if !ok {
				return
			}
			connection, _, err := hijacker.Hijack()
			if err == nil {
				_ = connection.Close()
			}
		case http.MethodDelete:
			state.deletes++
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer kubeAPI.Close()
	client, err := kubernetes.NewForConfig(&rest.Config{Host: kubeAPI.URL})
	if err != nil {
		t.Fatalf("create Kubernetes transport client: %v", err)
	}
	generated := []string{"abcdef", "aaaaaaaaaaaaaaaa"}
	service := issuer.Issuer{
		Store:             kube.NewSecretStore(client, "kube-system"),
		MinTTLSeconds:     60,
		DefaultTTLSeconds: 600,
		MaxTTLSeconds:     3600,
		BootstrapConfig: issuer.BootstrapKubeconfig{
			APIServer:   "https://10.0.0.1:6443",
			ClusterName: "kubernetes",
			CADataPEM:   []byte("ca-data"),
		},
		GenerateString: func(int) (string, error) {
			value := generated[0]
			generated = generated[1:]
			return value, nil
		},
	}
	var auditOutput bytes.Buffer
	handlers := api.Handlers{
		Issuer:   tokenIssuerAdapter{issuer: service},
		AuditLog: audit.New(slog.New(slog.NewJSONHandler(&auditOutput, nil))),
	}
	request := httptest.NewRequest(http.MethodPost, "/v1/bootstrap-token/issue", strings.NewReader(`{"user":"alice","reason":"initial-enrollment","ttlSeconds":600}`))
	response := httptest.NewRecorder()

	handlers.IssueBootstrapToken(response, request)

	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("issue status = %d, want %d", response.Code, http.StatusServiceUnavailable)
	}
	var errorResponse api.ErrorResponse
	if err := json.Unmarshal(response.Body.Bytes(), &errorResponse); err != nil {
		t.Fatalf("decode issue error response: %v", err)
	}
	if errorResponse.Error != "credential creation outcome uncertain" {
		t.Fatal("issue response did not report the uncertain create outcome")
	}
	state.Lock()
	creates := state.creates
	deletes := state.deletes
	accepted := state.accepted
	state.Unlock()
	if creates != 1 {
		t.Fatalf("Secret create attempts = %d, want 1", creates)
	}
	if !accepted {
		t.Fatal("test API did not accept the Secret create before dropping the response")
	}
	if deletes != 0 {
		t.Fatal("uncertain Secret create triggered unsafe deletion")
	}
	auditLine := auditOutput.String()
	if !strings.Contains(auditLine, `"result":"uncertain"`) || !strings.Contains(auditLine, `"token_id_redacted":true`) {
		t.Fatal("audit log did not expose the redacted uncertain outcome")
	}
	if strings.Contains(auditLine, "abcdef") || strings.Contains(auditLine, "aaaaaaaaaaaaaaaa") {
		t.Fatal("uncertain create audit log leaked credential material")
	}
}

func assertStatus(t *testing.T, handler http.Handler, method, path string, body io.Reader, want int) {
	t.Helper()
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(method, path, body))
	if response.Code != want {
		t.Fatalf("%s %s status = %d, want %d", method, path, response.Code, want)
	}
}

func unusedAddress(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("allocate address: %v", err)
	}
	address := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatalf("release address: %v", err)
	}
	return address
}

func waitForHTTP(t *testing.T, url string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		response, err := http.Get(url)
		if err == nil {
			response.Body.Close()
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("server at %s did not start", url)
}
