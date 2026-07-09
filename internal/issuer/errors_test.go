package issuer

import (
	"errors"
	"testing"
)

func TestWrapErrorUnwrap(t *testing.T) {
	inner := errors.New("boom")
	err := WrapError(ErrorCodeUnavailable, "wrapped", inner)

	var serviceErr *Error
	if !errors.As(err, &serviceErr) {
		t.Fatal("errors.As() = false, want true")
	}
	if serviceErr.Code != ErrorCodeUnavailable {
		t.Fatalf("serviceErr.Code = %q", serviceErr.Code)
	}
	if !errors.Is(err, inner) {
		t.Fatal("errors.Is() = false, want true")
	}
}
