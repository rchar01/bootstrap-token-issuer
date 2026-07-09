package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"codeberg.org/rch/bootstrap-token-issuer/internal/audit"
	"codeberg.org/rch/bootstrap-token-issuer/internal/issuer"
)

type TokenIssuer interface {
	IssueToken(ctx context.Context, req IssueBootstrapTokenRequest) (IssueBootstrapTokenResponse, error)
	RevokeToken(ctx context.Context, req RevokeBootstrapTokenRequest) (RevokeBootstrapTokenResponse, error)
}

type ReadinessChecker interface {
	Ready(ctx context.Context) error
}

type Handlers struct {
	Issuer   TokenIssuer
	Ready    ReadinessChecker
	AuditLog audit.Logger
}

func (h Handlers) IssueBootstrapToken(w http.ResponseWriter, r *http.Request) {
	var req IssueBootstrapTokenRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := ValidateIssueBootstrapTokenRequest(req); err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if h.Issuer == nil {
		WriteError(w, http.StatusNotImplemented, "token issuance not implemented")
		return
	}

	resp, err := h.Issuer.IssueToken(r.Context(), req)
	if err != nil {
		h.auditEvent(r, audit.Event{Action: "issue", User: req.User, Result: "error", ErrorReason: err.Error()})
		status := mapServiceError(err)
		WriteError(w, status, serviceErrorMessage(status, err))
		return
	}

	h.auditEvent(r, audit.Event{Action: "issue", TokenIDRedacted: true, User: req.User, Result: "success"})
	writeJSON(w, http.StatusCreated, resp)
}

func (h Handlers) RevokeBootstrapToken(w http.ResponseWriter, r *http.Request) {
	var req RevokeBootstrapTokenRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := ValidateRevokeBootstrapTokenRequest(req); err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if h.Issuer == nil {
		WriteError(w, http.StatusNotImplemented, "token revoke not implemented")
		return
	}

	resp, err := h.Issuer.RevokeToken(r.Context(), req)
	if err != nil {
		h.auditEvent(r, audit.Event{Action: "revoke", TokenIDRedacted: true, Result: "error", ErrorReason: err.Error()})
		status := mapServiceError(err)
		WriteError(w, status, serviceErrorMessage(status, err))
		return
	}

	h.auditEvent(r, audit.Event{Action: "revoke", TokenIDRedacted: true, Result: "success"})
	writeJSON(w, http.StatusOK, resp)
}

func (h Handlers) Healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h Handlers) Readyz(w http.ResponseWriter, r *http.Request) {
	if h.Ready == nil {
		WriteError(w, http.StatusNotImplemented, "readiness not configured")
		return
	}
	if err := h.Ready.Ready(r.Context()); err != nil {
		WriteError(w, http.StatusServiceUnavailable, "not ready")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func mapServiceError(err error) int {
	if err == nil {
		return http.StatusOK
	}
	var serviceErr *issuer.Error
	if errors.As(err, &serviceErr) {
		switch serviceErr.Code {
		case issuer.ErrorCodeInvalidArgument:
			return http.StatusBadRequest
		case issuer.ErrorCodeUnauthorized:
			return http.StatusUnauthorized
		case issuer.ErrorCodeForbidden:
			return http.StatusForbidden
		case issuer.ErrorCodeConflict:
			return http.StatusConflict
		case issuer.ErrorCodeUnavailable:
			return http.StatusServiceUnavailable
		default:
			return http.StatusInternalServerError
		}
	}
	return http.StatusInternalServerError
}

func serviceErrorMessage(status int, err error) string {
	switch status {
	case http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden, http.StatusConflict:
		return err.Error()
	case http.StatusServiceUnavailable:
		return "dependency unavailable"
	default:
		return "internal error"
	}
}

func (h Handlers) auditEvent(r *http.Request, event audit.Event) {
	event.RequestID = RequestIDFromContext(r.Context())
	h.AuditLog.Log(event)
}
