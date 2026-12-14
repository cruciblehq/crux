package agent

import (
	"errors"
	"testing"
)

func TestErrorError(t *testing.T) {
	e := &Error{
		Code:    ErrorCodeImageNotFound,
		Message: "missing",
	}
	if got := e.Error(); got != "image_not_found: missing" {
		t.Errorf("Error() = %q, want %q", got, "image_not_found: missing")
	}
}

func TestErrorValidate(t *testing.T) {
	e := &Error{
		Code:    ErrorCodeImageNotFound,
		Message: "missing",
	}
	if err := e.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestErrorValidate_UnknownCode(t *testing.T) {
	e := &Error{
		Code:    "nonsense",
		Message: "missing",
	}
	if err := e.Validate(); !errors.Is(err, ErrInvalidErrorCode) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidErrorCode)
	}
}

func TestErrorValidate_EmptyMessage(t *testing.T) {
	e := &Error{Code: ErrorCodeImageNotFound}
	if err := e.Validate(); !errors.Is(err, ErrInvalidError) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidError)
	}
}
