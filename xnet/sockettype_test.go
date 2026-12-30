package xnet

import (
	"errors"
	"testing"
)

func TestSocketTypeValidate(t *testing.T) {
	for _, typ := range []SocketType{SocketStream, SocketDatagram, SocketSeqpacket} {
		if err := typ.Validate(); err != nil {
			t.Errorf("Validate(%q) = %v, want nil", typ, err)
		}
	}
}

func TestSocketTypeValidate_Unknown(t *testing.T) {
	if err := SocketType("raw").Validate(); !errors.Is(err, ErrInvalidSocketType) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidSocketType)
	}
}

func TestSocketTypeString(t *testing.T) {
	if got := SocketSeqpacket.String(); got != "seqpacket" {
		t.Errorf("String() = %q, want %q", got, "seqpacket")
	}
}
