package manifest

import (
	"errors"
	"testing"

	"github.com/cruciblehq/crux/crex"
)

func TestProtocolValidate(t *testing.T) {
	if err := ProtocolTCP.Validate(); err != nil {
		t.Errorf("ProtocolTCP.Validate() = %v, want nil", err)
	}
	if err := ProtocolUDP.Validate(); err != nil {
		t.Errorf("ProtocolUDP.Validate() = %v, want nil", err)
	}
}

func TestProtocolValidateUnsupported(t *testing.T) {
	err := Protocol("sctp").Validate()
	if !errors.Is(err, ErrInvalidProtocol) {
		t.Fatalf("Validate() = %v, want %v", err, ErrInvalidProtocol)
	}
	if got, want := crex.Reason(err), `protocol "sctp" is neither tcp nor udp`; got != want {
		t.Errorf("reason = %q, want %q", got, want)
	}
}

func TestProtocolString(t *testing.T) {
	if got := ProtocolUDP.String(); got != "udp" {
		t.Errorf("String() = %q, want %q", got, "udp")
	}
}
