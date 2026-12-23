package manifest

import (
	"errors"
	"testing"
)

func TestPortValidate(t *testing.T) {
	if err := (Port{Number: 5432, Protocol: ProtocolTCP}).Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestPortValidateNoNumber(t *testing.T) {
	err := Port{Protocol: ProtocolTCP}.Validate()
	if !errors.Is(err, ErrInvalidPort) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidPort)
	}
}

func TestPortValidateProtocol(t *testing.T) {
	err := Port{Number: 53, Protocol: "sctp"}.Validate()
	if !errors.Is(err, ErrInvalidPort) || !errors.Is(err, ErrInvalidProtocol) {
		t.Errorf("Validate() = %v, want %v and %v", err, ErrInvalidPort, ErrInvalidProtocol)
	}
}
