package issuer

import (
	"context"
	"errors"
	"testing"
)

type fakeDependencyChecker struct{ err error }

func (f fakeDependencyChecker) Ready(context.Context) error { return f.err }

func TestReadinessReady(t *testing.T) {
	r := Readiness{ConfigLoaded: true, KubernetesClientInitialized: true, Dependency: fakeDependencyChecker{}}
	if err := r.Ready(context.Background()); err != nil {
		t.Fatalf("Ready() error = %v", err)
	}
}

func TestReadinessFailsWhenKubeClientMissing(t *testing.T) {
	r := Readiness{ConfigLoaded: true, KubernetesClientInitialized: false}
	if err := r.Ready(context.Background()); err == nil {
		t.Fatal("Ready() error = nil, want error")
	}
}

func TestReadinessFailsWhenDependencyFails(t *testing.T) {
	r := Readiness{ConfigLoaded: true, KubernetesClientInitialized: true, Dependency: fakeDependencyChecker{err: errors.New("rbac denied")}}
	if err := r.Ready(context.Background()); err == nil {
		t.Fatal("Ready() error = nil, want error")
	}
}
