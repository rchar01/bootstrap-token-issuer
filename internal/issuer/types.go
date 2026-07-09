package issuer

import "time"

type IssueRequest struct {
	User       string
	Reason     string
	TTLSeconds int
}

type IssueResponse struct {
	TokenID             string
	ExpiresAt           time.Time
	BootstrapKubeconfig string
}

type RevokeRequest struct {
	TokenID string
}

type RevokeResponse struct {
	Revoked bool
}

type Token struct {
	ID        string
	Secret    string
	Full      string
	User      string
	Reason    string
	IssuedAt  time.Time
	ExpiresAt time.Time
}

type BootstrapKubeconfig struct {
	APIServer   string
	ClusterName string
	CADataPEM   []byte
}
