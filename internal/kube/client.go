package kube

import (
	"context"
	"errors"
	"fmt"

	authorizationv1 "k8s.io/api/authorization/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

var ErrSecretAlreadyExists = errors.New("secret already exists")

type SecretStore struct {
	client    kubernetes.Interface
	namespace string
}

func NewInClusterClient(namespace string) (*SecretStore, error) {
	config, err := rest.InClusterConfig()
	if err != nil {
		return nil, err
	}
	client, err := kubernetes.NewForConfig(config)
	if err != nil {
		return nil, err
	}
	return NewSecretStore(client, namespace), nil
}

func NewSecretStore(client kubernetes.Interface, namespace string) *SecretStore {
	return &SecretStore{client: client, namespace: namespace}
}

func (s *SecretStore) CreateSecret(ctx context.Context, secret *corev1.Secret) error {
	if secret == nil {
		return errors.New("secret is required")
	}
	_, err := s.client.CoreV1().Secrets(s.namespace).Create(ctx, secret, metav1.CreateOptions{})
	if apierrors.IsAlreadyExists(err) {
		return ErrSecretAlreadyExists
	}
	return err
}

func (s *SecretStore) DeleteSecret(ctx context.Context, name string) (bool, error) {
	err := s.client.CoreV1().Secrets(s.namespace).Delete(ctx, name, metav1.DeleteOptions{})
	if apierrors.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func (s *SecretStore) Ready(ctx context.Context) error {
	if s == nil || s.client == nil {
		return errors.New("kubernetes client is required")
	}
	for _, verb := range []string{"create", "delete"} {
		review := &authorizationv1.SelfSubjectAccessReview{
			Spec: authorizationv1.SelfSubjectAccessReviewSpec{
				ResourceAttributes: &authorizationv1.ResourceAttributes{
					Namespace: s.namespace,
					Verb:      verb,
					Group:     "",
					Resource:  "secrets",
				},
			},
		}
		resp, err := s.client.AuthorizationV1().SelfSubjectAccessReviews().Create(ctx, review, metav1.CreateOptions{})
		if err != nil {
			return fmt.Errorf("check %s secrets access in %s: %w", verb, s.namespace, err)
		}
		if !resp.Status.Allowed {
			reason := resp.Status.Reason
			if reason == "" {
				reason = "access denied"
			}
			return fmt.Errorf("service account cannot %s secrets in %s: %s", verb, s.namespace, reason)
		}
	}
	return nil
}
