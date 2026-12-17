package agent

import (
	"errors"
	"testing"
)

func TestCapabilityValidate(t *testing.T) {
	if err := CapabilityChown.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestCapabilityValidateRejectsSysAdmin(t *testing.T) {
	if err := Capability("CAP_SYS_ADMIN").Validate(); !errors.Is(err, ErrInvalidExecOptions) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidExecOptions)
	}
}

func TestCapabilityValidateRejectsNetRaw(t *testing.T) {
	if err := Capability("CAP_NET_RAW").Validate(); !errors.Is(err, ErrInvalidExecOptions) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidExecOptions)
	}
}

func TestCapabilityValidateRejectsLowercase(t *testing.T) {
	if err := Capability("cap_chown").Validate(); !errors.Is(err, ErrInvalidExecOptions) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidExecOptions)
	}
}
