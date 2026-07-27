package kube

import (
	"context"
	"errors"
	"fmt"

	authorizationv1 "k8s.io/api/authorization/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

var (
	ErrSecretAlreadyExists          = errors.New("secret already exists")
	ErrSecretCreateOutcomeUncertain = errors.New("secret create outcome uncertain")
)

type SecretStore struct {
	client    kubernetes.Interface
	namespace string
}

type SecretIdentity struct {
	UID             types.UID
	ResourceVersion string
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

func (s *SecretStore) CreateSecret(ctx context.Context, secret *corev1.Secret) (SecretIdentity, error) {
	if secret == nil {
		return SecretIdentity{}, errors.New("secret is required")
	}
	created, err := s.client.CoreV1().Secrets(s.namespace).Create(ctx, secret, metav1.CreateOptions{})
	if apierrors.IsAlreadyExists(err) {
		return SecretIdentity{}, ErrSecretAlreadyExists
	}
	if err != nil {
		if secretCreateDefinitelyRejected(err) {
			return SecretIdentity{}, err
		}
		return SecretIdentity{}, &secretCreateUncertainError{err: err}
	}
	return SecretIdentity{UID: created.UID, ResourceVersion: created.ResourceVersion}, nil
}

func secretCreateDefinitelyRejected(err error) bool {
	return apierrors.IsInvalid(err) ||
		apierrors.IsBadRequest(err) ||
		apierrors.IsUnauthorized(err) ||
		apierrors.IsForbidden(err) ||
		apierrors.IsNotFound(err) ||
		apierrors.IsMethodNotSupported(err) ||
		apierrors.IsUnsupportedMediaType(err) ||
		apierrors.IsRequestEntityTooLargeError(err)
}

type secretCreateUncertainError struct {
	err error
}

func (e *secretCreateUncertainError) Error() string { return ErrSecretCreateOutcomeUncertain.Error() }

func (e *secretCreateUncertainError) Unwrap() error { return e.err }

func (e *secretCreateUncertainError) Is(target error) bool {
	return target == ErrSecretCreateOutcomeUncertain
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

func (s *SecretStore) DeleteSecretIfUnchanged(ctx context.Context, name string, identity SecretIdentity) error {
	if name == "" || identity.UID == "" || identity.ResourceVersion == "" {
		return errors.New("secret name, uid, and resource version are required")
	}
	uid := identity.UID
	resourceVersion := identity.ResourceVersion
	err := s.client.CoreV1().Secrets(s.namespace).Delete(ctx, name, metav1.DeleteOptions{
		Preconditions: &metav1.Preconditions{
			UID:             &uid,
			ResourceVersion: &resourceVersion,
		},
	})
	if err != nil {
		return &storeError{message: "conditional secret deletion failed", err: err}
	}
	return nil
}

type storeError struct {
	message string
	err     error
}

func (e *storeError) Error() string { return e.message }

func (e *storeError) Unwrap() error { return e.err }

func (e *storeError) Status() metav1.Status {
	var status apierrors.APIStatus
	if errors.As(e.err, &status) {
		underlying := status.Status()
		return metav1.Status{Status: metav1.StatusFailure, Message: e.message, Reason: underlying.Reason, Code: underlying.Code}
	}
	return metav1.Status{Status: metav1.StatusFailure, Message: e.message, Reason: metav1.StatusReasonUnknown}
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
