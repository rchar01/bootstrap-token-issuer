package issuer

import (
	"context"
	"regexp"

	"codeberg.org/rch/bootstrap-token-issuer/internal/kube"
)

var bootstrapTokenIDPattern = regexp.MustCompile(`^[a-z0-9]{6}$`)

func (i Issuer) Revoke(ctx context.Context, req RevokeRequest) (RevokeResponse, error) {
	tokenID := req.TokenID
	if !bootstrapTokenIDPattern.MatchString(tokenID) {
		return RevokeResponse{}, NewError(ErrorCodeInvalidArgument, "tokenId must match [a-z0-9]{6}")
	}
	if i.Store == nil {
		return RevokeResponse{}, NewError(ErrorCodeInternal, "secret store is required")
	}

	secretName := kube.BootstrapTokenSecretName(tokenID)
	revoked, err := i.Store.DeleteSecret(ctx, secretName)
	if err != nil {
		return RevokeResponse{}, WrapError(ErrorCodeUnavailable, "failed to delete bootstrap token secret", err)
	}

	return RevokeResponse{
		Revoked: revoked,
	}, nil
}
