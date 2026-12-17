package agent

import (
	"errors"
	"testing"
)

func TestExecOptionsValidate(t *testing.T) {
	o := ExecOptions{
		Capabilities: []Capability{CapabilityChown, CapabilitySetuid},
	}
	if err := o.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestExecOptionsValidateRejectsCapability(t *testing.T) {
	o := ExecOptions{
		Capabilities: []Capability{CapabilityChown, "CAP_SYS_MODULE"},
	}
	if err := o.Validate(); !errors.Is(err, ErrInvalidExecOptions) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidExecOptions)
	}
}
