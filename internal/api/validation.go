package api

import (
	"errors"
	"strings"
)

func ValidateIssueBootstrapTokenRequest(req IssueBootstrapTokenRequest) error {
	if strings.TrimSpace(req.User) == "" {
		return errors.New("user is required")
	}
	if req.TTLSeconds < 0 {
		return errors.New("ttlSeconds must be zero or positive")
	}
	switch req.Reason {
	case "initial-enrollment", "login-recovery", "manual-recovery":
	default:
		return errors.New("reason must be one of initial-enrollment, login-recovery, manual-recovery")
	}
	return nil
}

func ValidateRevokeBootstrapTokenRequest(req RevokeBootstrapTokenRequest) error {
	if strings.TrimSpace(req.TokenID) == "" {
		return errors.New("tokenId is required")
	}
	return nil
}
