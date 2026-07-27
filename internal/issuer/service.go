package issuer

import (
	"context"
	"errors"

	"codeberg.org/rch/bootstrap-token-issuer/internal/kube"
	corev1 "k8s.io/api/core/v1"
)

const (
	bootstrapTokenIDLength     = 6
	bootstrapTokenSecretLength = 16
	maxGenerationAttempts      = 5
	maxSubjectLength           = 256
	defaultGenerationAlphabet  = "abcdefghijklmnopqrstuvwxyz0123456789"
	bastionBootstrapGroup      = "system:bootstrappers:platform-users"
)

var errTokenIDCollision = errors.New("token id collision")

type SecretStore interface {
	CreateSecret(ctx context.Context, secret *corev1.Secret) (kube.SecretIdentity, error)
	DeleteSecret(ctx context.Context, name string) (bool, error)
}

var errSecretAlreadyExists = kube.ErrSecretAlreadyExists
