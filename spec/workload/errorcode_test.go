package workload

import (
	"errors"
	"net/http"
	"testing"
)

func TestErrorCodeHTTPStatus(t *testing.T) {
	cases := []struct {
		code ErrorCode
		want int
	}{
		{ErrorCodeWorkerNotIdentified, http.StatusForbidden},
		{ErrorCodeEndpointNotFound, http.StatusNotFound},
		{ErrorCodeTooManyRequests, http.StatusTooManyRequests},
		{ErrorCodeInternalError, http.StatusInternalServerError},
		{"unknown", http.StatusInternalServerError},
	}
	for _, c := range cases {
		if got := c.code.HTTPStatus(); got != c.want {
			t.Errorf("ErrorCode(%q).HTTPStatus() = %d, want %d", c.code, got, c.want)
		}
	}
}

func TestValidateErrorCode_Unknown(t *testing.T) {
	if err := validateErrorCode("unknown"); !errors.Is(err, ErrInvalidErrorCode) {
		t.Errorf("validateErrorCode() = %v, want %v", err, ErrInvalidErrorCode)
	}
}
