package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"codeberg.org/rch/bootstrap-token-issuer/internal/audit"
	"codeberg.org/rch/bootstrap-token-issuer/internal/issuer"
)

type fakeTokenIssuer struct {
	issueResp  IssueBootstrapTokenResponse
	revokeResp RevokeBootstrapTokenResponse
	issueErr   error
	revokeErr  error
}

func (f fakeTokenIssuer) IssueToken(_ context.Context, _ IssueBootstrapTokenRequest) ([]byte, error) {
	if f.issueErr != nil {
		return nil, f.issueErr
	}
	return json.Marshal(f.issueResp)
}

func (f fakeTokenIssuer) RevokeToken(_ context.Context, _ RevokeBootstrapTokenRequest) (RevokeBootstrapTokenResponse, error) {
	return f.revokeResp, f.revokeErr
}

type fakeReadiness struct{ err error }

func (f fakeReadiness) Ready(context.Context) error { return f.err }

func TestIssueBootstrapTokenReturnsCreated(t *testing.T) {
	tokenID := "abc" + "def"
	h := Handlers{Issuer: fakeTokenIssuer{issueResp: IssueBootstrapTokenResponse{TokenID: tokenID, ExpiresAt: time.Date(2026, 4, 2, 12, 34, 56, 0, time.UTC), BootstrapKubeconfig: "apiVersion: v1"}}}
	req := httptest.NewRequest(http.MethodPost, "/v1/bootstrap-token/issue", strings.NewReader(`{"user":"alice","reason":"initial-enrollment","ttlSeconds":600}`))
	res := httptest.NewRecorder()

	h.IssueBootstrapToken(res, req)

	if res.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusCreated)
	}
	var body IssueBootstrapTokenResponse
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.TokenID != tokenID {
		t.Fatal("issue response returned an unexpected token ID")
	}
	if body.BootstrapKubeconfig == "" {
		t.Fatal("BootstrapKubeconfig = empty")
	}
}

func TestIssueBootstrapTokenAuditRedactsTokenID(t *testing.T) {
	tokenID := "abc" + "def"
	var auditOutput bytes.Buffer
	h := Handlers{
		Issuer:   fakeTokenIssuer{issueResp: IssueBootstrapTokenResponse{TokenID: tokenID, ExpiresAt: time.Date(2026, 4, 2, 12, 34, 56, 0, time.UTC), BootstrapKubeconfig: "apiVersion: v1"}},
		AuditLog: audit.New(slog.New(slog.NewJSONHandler(&auditOutput, nil))),
	}
	req := httptest.NewRequest(http.MethodPost, "/v1/bootstrap-token/issue", strings.NewReader(`{"user":"alice","reason":"initial-enrollment","ttlSeconds":600}`))
	res := httptest.NewRecorder()

	h.IssueBootstrapToken(res, req)

	logLine := auditOutput.String()
	if strings.Contains(logLine, tokenID) {
		t.Fatal("audit log contains raw token ID")
	}
	if !strings.Contains(logLine, "token_id_redacted") {
		t.Fatal("audit log missing token redaction marker")
	}
}

func TestIssueBootstrapTokenMapsValidationFailure(t *testing.T) {
	h := Handlers{Issuer: fakeTokenIssuer{issueErr: issuer.NewError(issuer.ErrorCodeInvalidArgument, "user is required")}}
	req := httptest.NewRequest(http.MethodPost, "/v1/bootstrap-token/issue", strings.NewReader(`{"user":"alice","reason":"initial-enrollment"}`))
	res := httptest.NewRecorder()

	h.IssueBootstrapToken(res, req)

	if res.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusBadRequest)
	}
}

func TestIssueBootstrapTokenRejectsInvalidJSON(t *testing.T) {
	h := Handlers{Issuer: fakeTokenIssuer{}}
	req := httptest.NewRequest(http.MethodPost, "/v1/bootstrap-token/issue", strings.NewReader(`{"user":`))
	res := httptest.NewRecorder()

	h.IssueBootstrapToken(res, req)

	if res.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusBadRequest)
	}
}

func TestIssueBootstrapTokenRejectsOversizedBody(t *testing.T) {
	h := Handlers{Issuer: fakeTokenIssuer{}}
	body := `{"user":"` + strings.Repeat("a", 1<<20) + `","reason":"initial-enrollment","ttlSeconds":600}`
	req := httptest.NewRequest(http.MethodPost, "/v1/bootstrap-token/issue", strings.NewReader(body))
	res := httptest.NewRecorder()

	h.IssueBootstrapToken(res, req)

	if res.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusBadRequest)
	}
}

func TestIssueBootstrapTokenReturnsNotImplementedWhenIssuerMissing(t *testing.T) {
	h := Handlers{}
	req := httptest.NewRequest(http.MethodPost, "/v1/bootstrap-token/issue", strings.NewReader(`{"user":"alice","reason":"initial-enrollment","ttlSeconds":600}`))
	res := httptest.NewRecorder()

	h.IssueBootstrapToken(res, req)

	if res.Code != http.StatusNotImplemented {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusNotImplemented)
	}
}

func TestIssueBootstrapTokenMapsServiceErrors(t *testing.T) {
	tests := []struct {
		name      string
		err       error
		status    int
		wantError string
	}{
		{name: "conflict", err: issuer.NewError(issuer.ErrorCodeConflict, "collision"), status: http.StatusConflict, wantError: "collision"},
		{name: "unavailable", err: issuer.NewError(issuer.ErrorCodeUnavailable, "store unavailable"), status: http.StatusServiceUnavailable, wantError: "dependency unavailable"},
		{name: "create uncertain", err: issuer.NewError(issuer.ErrorCodeCreateUncertain, "bootstrap credential creation outcome uncertain"), status: http.StatusServiceUnavailable, wantError: "credential creation outcome uncertain"},
		{name: "internal", err: issuer.NewError(issuer.ErrorCodeInternal, "boom"), status: http.StatusInternalServerError, wantError: "internal error"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := Handlers{Issuer: fakeTokenIssuer{issueErr: tt.err}}
			req := httptest.NewRequest(http.MethodPost, "/v1/bootstrap-token/issue", strings.NewReader(`{"user":"alice","reason":"initial-enrollment","ttlSeconds":600}`))
			res := httptest.NewRecorder()

			h.IssueBootstrapToken(res, req)

			if res.Code != tt.status {
				t.Fatalf("status = %d, want %d", res.Code, tt.status)
			}
			var body ErrorResponse
			if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if body.Error != tt.wantError {
				t.Fatalf("error = %q, want %q", body.Error, tt.wantError)
			}
		})
	}
}

func TestIssueBootstrapTokenRedactsWrappedCredentialError(t *testing.T) {
	credential := "abcdef." + strings.Repeat("a", 16)
	var auditOutput bytes.Buffer
	h := Handlers{
		Issuer:   fakeTokenIssuer{issueErr: issuer.WrapError(issuer.ErrorCodeInternal, "prepare issue response", errors.New(credential))},
		AuditLog: audit.New(slog.New(slog.NewJSONHandler(&auditOutput, nil))),
	}
	req := httptest.NewRequest(http.MethodPost, "/v1/bootstrap-token/issue", strings.NewReader(`{"user":"alice","reason":"initial-enrollment","ttlSeconds":600}`))
	res := httptest.NewRecorder()

	h.IssueBootstrapToken(res, req)

	if strings.Contains(res.Body.String(), credential) || strings.Contains(auditOutput.String(), credential) {
		t.Fatal("credential leaked through issue error response or audit log")
	}
}

func TestRevokeBootstrapTokenReturnsOK(t *testing.T) {
	tokenID := "abc" + "def"
	h := Handlers{Issuer: fakeTokenIssuer{revokeResp: RevokeBootstrapTokenResponse{Revoked: true}}}
	req := httptest.NewRequest(http.MethodPost, "/v1/bootstrap-token/revoke", strings.NewReader(`{"tokenId":"`+tokenID+`"}`))
	res := httptest.NewRecorder()

	h.RevokeBootstrapToken(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusOK)
	}
}

func TestRevokeBootstrapTokenRejectsMissingTokenID(t *testing.T) {
	h := Handlers{Issuer: fakeTokenIssuer{}}
	req := httptest.NewRequest(http.MethodPost, "/v1/bootstrap-token/revoke", strings.NewReader(`{}`))
	res := httptest.NewRecorder()

	h.RevokeBootstrapToken(res, req)

	if res.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusBadRequest)
	}
}

func TestRevokeBootstrapTokenReturnsNotImplementedWhenIssuerMissing(t *testing.T) {
	tokenID := "abc" + "def"
	h := Handlers{}
	req := httptest.NewRequest(http.MethodPost, "/v1/bootstrap-token/revoke", strings.NewReader(`{"tokenId":"`+tokenID+`"}`))
	res := httptest.NewRecorder()

	h.RevokeBootstrapToken(res, req)

	if res.Code != http.StatusNotImplemented {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusNotImplemented)
	}
}

func TestReadyzReturnsServiceUnavailable(t *testing.T) {
	h := Handlers{Ready: fakeReadiness{err: errors.New("not ready")}}
	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	res := httptest.NewRecorder()

	h.Readyz(res, req)

	if res.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusServiceUnavailable)
	}
	if strings.Contains(res.Body.String(), "rbac") || !strings.Contains(res.Body.String(), "not ready") {
		t.Fatal("readiness response did not contain the sanitized error")
	}
}

func TestReadyzReturnsNotImplementedWhenMissingChecker(t *testing.T) {
	h := Handlers{}
	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	res := httptest.NewRecorder()

	h.Readyz(res, req)

	if res.Code != http.StatusNotImplemented {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusNotImplemented)
	}
}

func TestRequestIDSetsResponseHeader(t *testing.T) {
	handler := RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if RequestIDFromContext(r.Context()) == "" {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	res := httptest.NewRecorder()

	handler.ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusOK)
	}
	if res.Header().Get("X-Request-ID") == "" {
		t.Fatal("missing X-Request-ID header")
	}
}
