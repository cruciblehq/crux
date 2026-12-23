package agent

import (
	"errors"
	"testing"
)

func TestHandshakeRequestValidate(t *testing.T) {
	if err := (HandshakeRequest{Version: Version}).Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestHandshakeRequestValidateNoVersion(t *testing.T) {
	if err := (HandshakeRequest{}).Validate(); !errors.Is(err, ErrInvalidHandshakeRequest) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidHandshakeRequest)
	}
}

func TestHandshakeResponseValidate(t *testing.T) {
	if err := (HandshakeResponse{Version: Version}).Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestHandshakeResponseValidateNoVersion(t *testing.T) {
	if err := (HandshakeResponse{}).Validate(); !errors.Is(err, ErrInvalidHandshakeResponse) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidHandshakeResponse)
	}
}
