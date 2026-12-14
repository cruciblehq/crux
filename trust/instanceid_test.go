package trust

import (
	"encoding/hex"
	"errors"
	"testing"
)

func TestNewInstanceID(t *testing.T) {
	id := NewInstanceID()
	if err := id.Validate(); err != nil {
		t.Errorf("NewInstanceID().Validate() = %v, want nil", err)
	}
	if NewInstanceID() == id {
		t.Error("NewInstanceID() returned the same id twice, want different")
	}
}

func TestInstanceIDName(t *testing.T) {
	id := InstanceID("0123456789abcdef0123456789abcdef")
	if got := id.Name(); got != "0123456789abcdef0123456789abcdef.instance.crucible" {
		t.Errorf("Name() = %q, want %q", got, "0123456789abcdef0123456789abcdef.instance.crucible")
	}
}

func TestInstanceIDValidate(t *testing.T) {
	if err := InstanceID("0123456789abcdef0123456789abcdef").Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
	if err := InstanceID("").Validate(); !errors.Is(err, ErrInvalidInstanceID) {
		t.Errorf("empty Validate() = %v, want %v", err, ErrInvalidInstanceID)
	}
	if err := InstanceID("0123456789ABCDEF0123456789ABCDEF").Validate(); !errors.Is(err, ErrInvalidInstanceID) {
		t.Errorf("uppercase Validate() = %v, want %v", err, ErrInvalidInstanceID)
	}
	if err := InstanceID("0123456789abcdef0123456789abcdeg").Validate(); !errors.Is(err, ErrInvalidInstanceID) {
		t.Errorf("non hex Validate() = %v, want %v", err, ErrInvalidInstanceID)
	}
	if err := InstanceID("0123456789abcdef").Validate(); !errors.Is(err, ErrInvalidInstanceID) {
		t.Errorf("short Validate() = %v, want %v", err, ErrInvalidInstanceID)
	}
}

func TestRandHex(t *testing.T) {
	s := randHex(8)
	if len(s) != 16 {
		t.Fatalf("len(randHex(8)) = %d, want 16", len(s))
	}
	if _, err := hex.DecodeString(s); err != nil {
		t.Fatalf("randHex(8) = %q, want hex", s)
	}
	if s == randHex(8) {
		t.Fatalf("randHex(8) returned %q twice", s)
	}
}
