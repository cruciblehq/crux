package agent

import (
	"errors"
	"net/http"
	"testing"
)

func TestValidateErrorCode(t *testing.T) {
	if err := validateErrorCode(ErrorCodeContainerRunning); err != nil {
		t.Errorf("validateErrorCode(%q) = %v, want nil", ErrorCodeContainerRunning, err)
	}
}

func TestValidateErrorCode_Unknown(t *testing.T) {
	if err := validateErrorCode("image_not_found "); !errors.Is(err, ErrInvalidErrorCode) {
		t.Errorf("validateErrorCode() = %v, want %v", err, ErrInvalidErrorCode)
	}
}

func TestValidateErrorCode_Empty(t *testing.T) {
	if err := validateErrorCode(""); !errors.Is(err, ErrInvalidErrorCode) {
		t.Errorf("validateErrorCode() = %v, want %v", err, ErrInvalidErrorCode)
	}
}

func TestErrorCodeHTTPStatus(t *testing.T) {
	cases := []struct {
		code ErrorCode
		want int
	}{
		{ErrorCodeBadRequest, http.StatusBadRequest},
		{ErrorCodeImageNotFound, http.StatusNotFound},
		{ErrorCodePathNotFound, http.StatusNotFound},
		{ErrorCodeContainerNotFound, http.StatusNotFound},
		{ErrorCodeContainerRunning, http.StatusConflict},
		{ErrorCodeContainerNotRunning, http.StatusConflict},
		{ErrorCodeBlueprintNotFound, http.StatusNotFound},
		{ErrorCodeBlueprintExists, http.StatusConflict},
		{ErrorCodeBlueprintRunning, http.StatusConflict},
		{ErrorCodeBlueprintNotRunning, http.StatusConflict},
		{ErrorCodeUnsupportedLocalResource, http.StatusForbidden},
		{ErrorCodeUnsupportedFile, http.StatusUnprocessableEntity},
		{ErrorCodeInvalidDigest, http.StatusConflict},
		{ErrorCodeAgentNotEnrolled, http.StatusForbidden},
		{ErrorCodeAgentEnrolled, http.StatusConflict},
		{ErrorCodeEndpointNotFound, http.StatusNotFound},
		{ErrorCodeUnavailable, http.StatusServiceUnavailable},
		{ErrorCodeInternalError, http.StatusInternalServerError},
		{"unknown", http.StatusInternalServerError},
	}
	for _, c := range cases {
		if got := c.code.HTTPStatus(); got != c.want {
			t.Errorf("ErrorCode(%q).HTTPStatus() = %d, want %d", c.code, got, c.want)
		}
	}
}

func TestErrorCodeRefusal(t *testing.T) {
	if !ErrorCodeBlueprintNotFound.Refusal() {
		t.Errorf("ErrorCode(%q).Refusal() = false, want true", ErrorCodeBlueprintNotFound)
	}
	if ErrorCodeInternalError.Refusal() || ErrorCodeUnavailable.Refusal() {
		t.Error("Refusal() = true for internal_error or unavailable, want false")
	}
}
