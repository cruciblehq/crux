package registry

import (
	"errors"
	"testing"
)

func TestValidateErrorCode(t *testing.T) {
	if err := validateErrorCode(ErrorCodeNotFound); err != nil {
		t.Errorf("validateErrorCode(%q) = %v, want nil", ErrorCodeNotFound, err)
	}
}

func TestValidateErrorCode_Unknown(t *testing.T) {
	if err := validateErrorCode("unknown_code"); !errors.Is(err, ErrErrorCodeInvalid) {
		t.Errorf("validateErrorCode(%q) = %v, want %v", "unknown_code", err, ErrErrorCodeInvalid)
	}
}

func TestValidateErrorCode_Empty(t *testing.T) {
	if err := validateErrorCode(""); !errors.Is(err, ErrErrorCodeInvalid) {
		t.Errorf("validateErrorCode(%q) = %v, want %v", "", err, ErrErrorCodeInvalid)
	}
}
