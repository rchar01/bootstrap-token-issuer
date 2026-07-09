package audit

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

func TestLoggerRedactsTokenID(t *testing.T) {
	var out bytes.Buffer
	logger := New(slog.New(slog.NewJSONHandler(&out, nil)))

	logger.Log(Event{
		RequestID:       "req-1",
		Action:          "revoke",
		TokenIDRedacted: true,
		Result:          "success",
	})

	logLine := out.String()
	if strings.Contains(logLine, "token_id\":") {
		t.Fatalf("audit log contains raw token_id field: %s", logLine)
	}
	if !strings.Contains(logLine, "token_id_redacted") {
		t.Fatalf("audit log missing redaction marker: %s", logLine)
	}
	if strings.Contains(logLine, "abcdef") {
		t.Fatalf("audit log contains raw token ID: %s", logLine)
	}
}
