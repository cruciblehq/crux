package workload

import (
	"errors"
	"testing"
)

func TestErrorValidate(t *testing.T) {
	e := &Error{
		Code:    ErrorCodeWorkerNotIdentified,
		Message: "the calling process is not the worker of this socket",
	}
	if err := e.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestErrorValidate_NoMessage(t *testing.T) {
	e := &Error{Code: ErrorCodeInternalError}
	if err := e.Validate(); !errors.Is(err, ErrInvalidError) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidError)
	}
}

func TestErrorValidate_UnknownCode(t *testing.T) {
	e := &Error{
		Code:    "unknown",
		Message: "failure",
	}
	if err := e.Validate(); !errors.Is(err, ErrInvalidError) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidError)
	}
}
