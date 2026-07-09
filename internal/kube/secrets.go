package kube

import (
	"fmt"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

const bootstrapTokenSecretType corev1.SecretType = "bootstrap.kubernetes.io/token"
const timeFormat = "2006-01-02T15:04:05Z"

func BootstrapTokenSecretName(tokenID string) string {
	return fmt.Sprintf("bootstrap-token-%s", tokenID)
}

func RenderBootstrapSecret(namespace string, input RenderBootstrapSecretInput) *corev1.Secret {
	data := map[string]string{
		"token-id":                       input.TokenID,
		"token-secret":                   input.TokenSecret,
		"expiration":                     input.ExpiresAt.UTC().Format(timeFormat),
		"usage-bootstrap-authentication": "true",
	}
	if len(input.ExtraGroups) > 0 {
		data["auth-extra-groups"] = strings.Join(input.ExtraGroups, ",")
	}

	return &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      BootstrapTokenSecretName(input.TokenID),
			Namespace: namespace,
			Labels: map[string]string{
				"app.kubernetes.io/name":  "bootstrap-token-issuer",
				"issuer.myorg.io/managed": "true",
			},
			Annotations: map[string]string{
				"issuer.myorg.io/user":       input.User,
				"issuer.myorg.io/reason":     input.Reason,
				"issuer.myorg.io/issued-at":  input.IssuedAt.UTC().Format(timeFormat),
				"issuer.myorg.io/expires-at": input.ExpiresAt.UTC().Format(timeFormat),
			},
		},
		Type:       bootstrapTokenSecretType,
		StringData: data,
	}
}

type RenderBootstrapSecretInput struct {
	TokenID     string
	TokenSecret string
	User        string
	Reason      string
	ExtraGroups []string
	IssuedAt    time.Time
	ExpiresAt   time.Time
}
