package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"codeberg.org/rch/bootstrap-token-issuer/internal/api"
	"codeberg.org/rch/bootstrap-token-issuer/internal/audit"
	"codeberg.org/rch/bootstrap-token-issuer/internal/config"
	"codeberg.org/rch/bootstrap-token-issuer/internal/issuer"
	"codeberg.org/rch/bootstrap-token-issuer/internal/kube"
	"codeberg.org/rch/bootstrap-token-issuer/internal/observability"
	"codeberg.org/rch/bootstrap-token-issuer/internal/version"
)

func Run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	bootstrapCAData, err := os.ReadFile(cfg.BootstrapCAFile)
	if err != nil {
		return err
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	logger.Info(
		"starting bootstrap-token-issuer",
		"version", version.Version,
		"git_commit", version.GitCommit,
		"build_date", version.BuildDate,
		"bind_addr", cfg.BindAddr,
		"metrics_bind_addr", cfg.MetricsBindAddr,
	)

	secretStore, err := kube.NewInClusterClient(cfg.Namespace)
	if err != nil {
		return err
	}

	issuerService := issuer.Issuer{
		Namespace:         cfg.Namespace,
		Store:             secretStore,
		MinTTLSeconds:     cfg.MinTTLSeconds,
		DefaultTTLSeconds: cfg.DefaultTTLSeconds,
		MaxTTLSeconds:     cfg.MaxTTLSeconds,
		BootstrapConfig: issuer.BootstrapKubeconfig{
			APIServer:   cfg.BootstrapAPIServer,
			ClusterName: cfg.BootstrapClusterName,
			CADataPEM:   bootstrapCAData,
		},
	}

	metrics := observability.NewMetrics()
	auditLog := audit.Logger{}
	if cfg.AuditLogEnabled {
		auditLog = audit.New(logger)
	}

	handlers := api.Handlers{
		Issuer: tokenIssuerAdapter{issuer: issuerService},
		Ready: issuer.Readiness{
			ConfigLoaded:                true,
			KubernetesClientInitialized: secretStore != nil,
			Dependency:                  secretStore,
		},
		AuditLog: auditLog,
	}

	apiMux := newAPIMux(handlers, logger, metrics)
	servers := []httpServer{{
		name:   "api",
		server: newHTTPServer(cfg.BindAddr, apiMux),
	}}
	if cfg.MetricsEnabled {
		servers = append(servers, httpServer{
			name:   "metrics",
			server: newHTTPServer(cfg.MetricsBindAddr, newMetricsMux(metrics)),
		})
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	return serveHTTP(ctx, logger, servers)
}

func newAPIMux(handlers api.Handlers, logger *slog.Logger, metrics *observability.Metrics) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", handlers.Healthz)
	mux.HandleFunc("/readyz", handlers.Readyz)
	mux.Handle("/v1/bootstrap-token/issue", withMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			api.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		handlers.IssueBootstrapToken(w, r)
	}), logger, metrics, "/v1/bootstrap-token/issue"))
	mux.Handle("/v1/bootstrap-token/revoke", withMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			api.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		handlers.RevokeBootstrapToken(w, r)
	}), logger, metrics, "/v1/bootstrap-token/revoke"))
	return mux
}

func newMetricsMux(metrics *observability.Metrics) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/metrics", metrics.Handler())
	return mux
}

func newHTTPServer(address string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              address,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
}

type httpServer struct {
	name   string
	server *http.Server
}

func serveHTTP(ctx context.Context, logger *slog.Logger, servers []httpServer) error {
	listeners := make([]net.Listener, 0, len(servers))
	for _, candidate := range servers {
		listener, err := net.Listen("tcp", candidate.server.Addr)
		if err != nil {
			for _, opened := range listeners {
				_ = opened.Close()
			}
			return fmt.Errorf("listen on %s address: %w", candidate.name, err)
		}
		listeners = append(listeners, listener)
	}
	return serveHTTPListeners(ctx, logger, servers, listeners)
}

func serveHTTPListeners(ctx context.Context, logger *slog.Logger, servers []httpServer, listeners []net.Listener) error {
	errCh := make(chan error, len(servers))
	for idx := range servers {
		candidate := servers[idx]
		listener := listeners[idx]
		go func() {
			err := candidate.server.Serve(listener)
			if err != nil && !errors.Is(err, http.ErrServerClosed) {
				errCh <- fmt.Errorf("serve %s listener: %w", candidate.name, err)
				return
			}
			errCh <- nil
		}()
	}

	var serveErr error
	select {
	case <-ctx.Done():
	case serveErr = <-errCh:
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	for _, candidate := range servers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := candidate.server.Shutdown(shutdownCtx); err != nil && logger != nil {
				logger.Error("shutdown server", "listener", candidate.name, "error", err)
			}
		}()
	}
	wg.Wait()
	return serveErr
}

type tokenIssuerAdapter struct {
	issuer issuer.Issuer
}

func (a tokenIssuerAdapter) IssueToken(ctx context.Context, req api.IssueBootstrapTokenRequest) ([]byte, error) {
	return a.issuer.IssuePrepared(ctx, issuer.IssueRequest{
		User:       req.User,
		Reason:     req.Reason,
		TTLSeconds: req.TTLSeconds,
	}, func(resp issuer.IssueResponse) ([]byte, error) {
		return json.Marshal(api.IssueBootstrapTokenResponse{
			TokenID:             resp.TokenID,
			ExpiresAt:           resp.ExpiresAt,
			BootstrapKubeconfig: resp.BootstrapKubeconfig,
		})
	})
}

func (a tokenIssuerAdapter) RevokeToken(ctx context.Context, req api.RevokeBootstrapTokenRequest) (api.RevokeBootstrapTokenResponse, error) {
	resp, err := a.issuer.Revoke(ctx, issuer.RevokeRequest{TokenID: req.TokenID})
	if err != nil {
		return api.RevokeBootstrapTokenResponse{}, err
	}
	return api.RevokeBootstrapTokenResponse{
		Revoked: resp.Revoked,
	}, nil
}

func withMiddleware(handler http.Handler, logger *slog.Logger, metrics *observability.Metrics, route string) http.Handler {
	handler = api.AccessLog(logger)(handler)
	handler = api.RequestID(handler)
	handler = metrics.Middleware(route, handler)
	return handler
}
