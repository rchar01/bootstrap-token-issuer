package app

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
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

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", handlers.Healthz)
	mux.HandleFunc("/readyz", handlers.Readyz)
	if cfg.MetricsEnabled {
		mux.Handle("/metrics", metrics.Handler())
	}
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

	server := &http.Server{
		Addr:              cfg.BindAddr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			logger.Error("shutdown server", "error", err)
		}
	}()

	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

type tokenIssuerAdapter struct {
	issuer issuer.Issuer
}

func (a tokenIssuerAdapter) IssueToken(ctx context.Context, req api.IssueBootstrapTokenRequest) (api.IssueBootstrapTokenResponse, error) {
	resp, err := a.issuer.Issue(ctx, issuer.IssueRequest{
		User:       req.User,
		Reason:     req.Reason,
		TTLSeconds: req.TTLSeconds,
	})
	if err != nil {
		return api.IssueBootstrapTokenResponse{}, err
	}
	return api.IssueBootstrapTokenResponse{
		TokenID:             resp.TokenID,
		ExpiresAt:           resp.ExpiresAt,
		BootstrapKubeconfig: resp.BootstrapKubeconfig,
	}, nil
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
