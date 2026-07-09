package audit

import "log/slog"

type Logger struct {
	logger *slog.Logger
}

func New(logger *slog.Logger) Logger {
	return Logger{logger: logger}
}

func (l Logger) Info(msg string, args ...any) {
	if l.logger != nil {
		l.logger.Info(msg, args...)
	}
}

func (l Logger) Log(event Event) {
	if l.logger == nil {
		return
	}
	l.logger.Info(
		"audit_event",
		"request_id", event.RequestID,
		"remote_identity", event.RemoteIdentity,
		"action", event.Action,
		"token_id_redacted", event.TokenIDRedacted,
		"user", event.User,
		"result", event.Result,
		"error_reason", event.ErrorReason,
	)
}
