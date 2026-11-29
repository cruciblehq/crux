package agent

import (
	"errors"
	"net/http"
	"testing"
)

func TestValidateErrorCode(t *testing.T) {
	valid := []ErrorCode{
		ErrorCodeBadRequest,
		ErrorCodeNotFound,
		ErrorCodeConflict,
		ErrorCodePreconditionFailed,
		ErrorCodeInternalError,
	}
	for _, code := range valid {
		if err := validateErrorCode(code); err != nil {
			t.Errorf("validateErrorCode(%q) = %v, want nil", code, err)
		}
	}

	for _, code := range []ErrorCode{"", "unknown", "not_found "} {
		if err := validateErrorCode(code); !errors.Is(err, ErrErrorCodeInvalid) {
			t.Errorf("validateErrorCode(%q) = %v, want %v", code, err, ErrErrorCodeInvalid)
		}
	}
}

func TestErrorCodeHTTPStatus(t *testing.T) {
	cases := []struct {
		code ErrorCode
		want int
	}{
		{ErrorCodeBadRequest, http.StatusBadRequest},
		{ErrorCodeNotFound, http.StatusNotFound},
		{ErrorCodeConflict, http.StatusConflict},
		{ErrorCodePreconditionFailed, http.StatusPreconditionFailed},
		{ErrorCodeInternalError, http.StatusInternalServerError},
		{"unknown", http.StatusInternalServerError},
	}
	for _, c := range cases {
		if got := c.code.HTTPStatus(); got != c.want {
			t.Errorf("ErrorCode(%q).HTTPStatus() = %d, want %d", c.code, got, c.want)
		}
	}
}
