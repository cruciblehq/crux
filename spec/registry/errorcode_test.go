package registry

import (
	"errors"
	"net/http"
	"testing"
)

func TestValidateErrorCode(t *testing.T) {
	if err := validateErrorCode(ErrorCodeNotFound); err != nil {
		t.Errorf("validateErrorCode(%q) = %v, want nil", ErrorCodeNotFound, err)
	}
}

func TestValidateErrorCode_Unknown(t *testing.T) {
	if err := validateErrorCode("unknown_code"); !errors.Is(err, ErrInvalidErrorCode) {
		t.Errorf("validateErrorCode(%q) = %v, want %v", "unknown_code", err, ErrInvalidErrorCode)
	}
}

func TestValidateErrorCode_Empty(t *testing.T) {
	if err := validateErrorCode(""); !errors.Is(err, ErrInvalidErrorCode) {
		t.Errorf("validateErrorCode(%q) = %v, want %v", "", err, ErrInvalidErrorCode)
	}
}

func TestErrorCodeHTTPStatus(t *testing.T) {
	cases := []struct {
		code ErrorCode
		want int
	}{
		{ErrorCodeBadRequest, http.StatusBadRequest},
		{ErrorCodeUnauthorized, http.StatusUnauthorized},
		{ErrorCodeNotFound, http.StatusNotFound},
		{ErrorCodeNamespaceExists, http.StatusConflict},
		{ErrorCodeNamespaceNotEmpty, http.StatusConflict},
		{ErrorCodeResourceExists, http.StatusConflict},
		{ErrorCodeResourceNotEmpty, http.StatusConflict},
		{ErrorCodeReleaseExists, http.StatusConflict},
		{ErrorCodeReleasePublic, http.StatusConflict},
		{ErrorCodeReleaseSuperseded, http.StatusConflict},
		{ErrorCodeArchiveTooLarge, http.StatusRequestEntityTooLarge},
		{ErrorCodeInternalError, http.StatusInternalServerError},
		{"unknown", http.StatusInternalServerError},
	}
	for _, c := range cases {
		if got := c.code.HTTPStatus(); got != c.want {
			t.Errorf("ErrorCode(%q).HTTPStatus() = %d, want %d", c.code, got, c.want)
		}
	}
}
