package issuer

import "context"

type DependencyChecker interface {
	Ready(ctx context.Context) error
}

type Readiness struct {
	ConfigLoaded                bool
	KubernetesClientInitialized bool
	Dependency                  DependencyChecker
}

func (r Readiness) Ready(ctx context.Context) error {
	_ = ctx
	if !r.ConfigLoaded {
		return NewError(ErrorCodeInternal, "config not loaded")
	}
	if !r.KubernetesClientInitialized {
		return NewError(ErrorCodeInternal, "kubernetes client not initialized")
	}
	if r.Dependency != nil {
		return r.Dependency.Ready(ctx)
	}
	return nil
}
