package issuer

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"
	"time"

	"codeberg.org/rch/bootstrap-token-issuer/internal/kube"
)

type Issuer struct {
	Namespace         string
	Store             SecretStore
	MinTTLSeconds     int
	DefaultTTLSeconds int
	MaxTTLSeconds     int
	BootstrapConfig   BootstrapKubeconfig
	Now               func() time.Time
	GenerateString    func(int) (string, error)
}

type PrepareIssueResponse func(IssueResponse) ([]byte, error)

func (i Issuer) Issue(ctx context.Context, req IssueRequest) (IssueResponse, error) {
	resp, _, err := i.issue(ctx, req, nil)
	return resp, err
}

func (i Issuer) IssuePrepared(ctx context.Context, req IssueRequest, prepare PrepareIssueResponse) ([]byte, error) {
	if prepare == nil {
		return nil, NewError(ErrorCodeInternal, "issue response preparer is required")
	}
	_, prepared, err := i.issue(ctx, req, prepare)
	return prepared, err
}

func (i Issuer) issue(ctx context.Context, req IssueRequest, prepare PrepareIssueResponse) (IssueResponse, []byte, error) {
	if err := i.validateCreateRequest(req); err != nil {
		return IssueResponse{}, nil, err
	}
	if i.Store == nil {
		return IssueResponse{}, nil, NewError(ErrorCodeInternal, "secret store is required")
	}

	issuedAt := i.now().UTC()
	expiresAt := issuedAt.Add(time.Duration(i.effectiveTTL(req.TTLSeconds)) * time.Second)

	for attempt := 0; attempt < maxGenerationAttempts; attempt++ {
		tokenID, err := i.generateString(bootstrapTokenIDLength)
		if err != nil {
			return IssueResponse{}, nil, err
		}
		secretValue, err := i.generateString(bootstrapTokenSecretLength)
		if err != nil {
			return IssueResponse{}, nil, err
		}

		token := Token{
			ID:        tokenID,
			Secret:    secretValue,
			Full:      tokenID + "." + secretValue,
			User:      strings.TrimSpace(req.User),
			Reason:    req.Reason,
			IssuedAt:  issuedAt,
			ExpiresAt: expiresAt,
		}

		bootstrapKubeconfig, err := RenderBootstrapKubeconfig(i.BootstrapConfig, token.Full)
		if err != nil {
			return IssueResponse{}, nil, err
		}

		resp := IssueResponse{
			TokenID:             token.ID,
			ExpiresAt:           token.ExpiresAt,
			BootstrapKubeconfig: bootstrapKubeconfig,
		}
		var prepared []byte
		if prepare != nil {
			prepared, err = prepare(resp)
			if err != nil {
				return IssueResponse{}, nil, WrapError(ErrorCodeInternal, "prepare issue response", err)
			}
		}

		if _, err := i.Store.CreateSecret(ctx, kube.RenderBootstrapSecret(i.namespace(), kube.RenderBootstrapSecretInput{
			TokenID:     token.ID,
			TokenSecret: token.Secret,
			User:        token.User,
			Reason:      token.Reason,
			ExtraGroups: []string{bastionBootstrapGroup},
			IssuedAt:    token.IssuedAt,
			ExpiresAt:   token.ExpiresAt,
		})); err != nil {
			if errors.Is(err, errSecretAlreadyExists) {
				continue
			}
			if errors.Is(err, kube.ErrSecretCreateOutcomeUncertain) {
				return IssueResponse{}, nil, WrapError(ErrorCodeCreateUncertain, "bootstrap credential creation outcome uncertain", err)
			}
			return IssueResponse{}, nil, WrapError(ErrorCodeUnavailable, "failed to create bootstrap token secret", err)
		}

		return resp, prepared, nil
	}

	return IssueResponse{}, nil, WrapError(ErrorCodeConflict, "token id collision", errTokenIDCollision)
}

func (i Issuer) validateCreateRequest(req IssueRequest) error {
	if strings.TrimSpace(req.User) == "" {
		return NewError(ErrorCodeInvalidArgument, "user is required")
	}
	if len(req.User) > maxSubjectLength {
		return Errorf(ErrorCodeInvalidArgument, "user exceeds %d characters", maxSubjectLength)
	}
	if !isReasonAllowed(req.Reason) {
		return NewError(ErrorCodeInvalidArgument, "reason is invalid")
	}
	ttl := i.effectiveTTL(req.TTLSeconds)
	if ttl < i.MinTTLSeconds || ttl > i.MaxTTLSeconds {
		return Errorf(ErrorCodeInvalidArgument, "ttlSeconds must be between %d and %d", i.MinTTLSeconds, i.MaxTTLSeconds)
	}
	return nil
}

func (i Issuer) effectiveTTL(ttlSeconds int) int {
	if ttlSeconds == 0 {
		return i.DefaultTTLSeconds
	}
	return ttlSeconds
}

func (i Issuer) namespace() string {
	if i.Namespace != "" {
		return i.Namespace
	}
	return "kube-system"
}

func (i Issuer) now() time.Time {
	if i.Now != nil {
		return i.Now()
	}
	return time.Now()
}

func (i Issuer) generateString(length int) (string, error) {
	if i.GenerateString != nil {
		return i.GenerateString(length)
	}
	return randomString(length)
}

func randomString(length int) (string, error) {
	buffer := make([]byte, length)
	for idx := 0; idx < length; idx++ {
		for {
			var value [1]byte
			if _, err := rand.Read(value[:]); err != nil {
				return "", err
			}
			if int(value[0]) < len(defaultGenerationAlphabet)*(256/len(defaultGenerationAlphabet)) {
				buffer[idx] = defaultGenerationAlphabet[int(value[0])%len(defaultGenerationAlphabet)]
				break
			}
		}
	}
	return string(buffer), nil
}

func contains(values []string, candidate string) bool {
	for _, value := range values {
		if value == candidate {
			return true
		}
	}
	return false
}

func isReasonAllowed(reason string) bool {
	switch reason {
	case "initial-enrollment", "login-recovery", "manual-recovery":
		return true
	default:
		return false
	}
}
