package agent

import (
	"errors"
	"testing"
)

func TestSystemMountValidate(t *testing.T) {
	if err := SystemMountDev.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestSystemMountValidateRejectsSys(t *testing.T) {
	if err := SystemMount("sys").Validate(); !errors.Is(err, ErrInvalidExecOptions) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidExecOptions)
	}
}

func TestSystemMountValidateRejectsPath(t *testing.T) {
	if err := SystemMount("/etc").Validate(); !errors.Is(err, ErrInvalidExecOptions) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidExecOptions)
	}
}
