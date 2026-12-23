package agent

import (
	"errors"
	"testing"
)

func TestCertifyRequestValidate(t *testing.T) {
	if err := (CertifyRequest{Certificate: []byte{0x30}}).Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestCertifyRequestValidateNoCertificate(t *testing.T) {
	if err := (CertifyRequest{}).Validate(); !errors.Is(err, ErrInvalidCertifyRequest) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidCertifyRequest)
	}
}
