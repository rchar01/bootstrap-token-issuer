package api

import "time"

type IssueBootstrapTokenRequest struct {
	User       string `json:"user"`
	Reason     string `json:"reason"`
	TTLSeconds int    `json:"ttlSeconds"`
}

type IssueBootstrapTokenResponse struct {
	TokenID             string    `json:"tokenId"`
	ExpiresAt           time.Time `json:"expiresAt"`
	BootstrapKubeconfig string    `json:"bootstrapKubeconfig"`
}

type RevokeBootstrapTokenRequest struct {
	TokenID string `json:"tokenId"`
}

type RevokeBootstrapTokenResponse struct {
	Revoked bool `json:"revoked"`
}
