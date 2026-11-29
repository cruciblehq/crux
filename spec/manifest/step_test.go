package manifest

import (
	"errors"
	"testing"
)

func TestStepValidate_Unpack(t *testing.T) {
	s := Step{Unpack: "rootfs.tar.gz /"}
	if err := s.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestStepValidate_UnpackWithWorkdirAndUser(t *testing.T) {
	s := Step{Unpack: "rootfs.tar.gz /", Workdir: "/app", User: "0:0"}
	if err := s.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestStepValidate_UnpackAndRunMutuallyExclusive(t *testing.T) {
	s := Step{Unpack: "rootfs.tar.gz /", Run: "echo hi"}
	if err := s.Validate(); !errors.Is(err, ErrMutuallyExclusiveOps) {
		t.Errorf("Validate() = %v, want %v", err, ErrMutuallyExclusiveOps)
	}
}

func TestStepValidate_UnpackAndCopyMutuallyExclusive(t *testing.T) {
	s := Step{Unpack: "rootfs.tar.gz /", Copy: "a b"}
	if err := s.Validate(); !errors.Is(err, ErrMutuallyExclusiveOps) {
		t.Errorf("Validate() = %v, want %v", err, ErrMutuallyExclusiveOps)
	}
}

func TestStepValidate_UnpackRejectsShell(t *testing.T) {
	s := Step{Unpack: "rootfs.tar.gz /", Shell: "/bin/bash"}
	if err := s.Validate(); !errors.Is(err, ErrShellWithCopyOrUnpack) {
		t.Errorf("Validate() = %v, want %v", err, ErrShellWithCopyOrUnpack)
	}
}

func TestStepValidate_UnpackRejectsEnv(t *testing.T) {
	s := Step{Unpack: "rootfs.tar.gz /", Env: map[string]string{"A": "1"}}
	if err := s.Validate(); !errors.Is(err, ErrEnvWithCopyOrUnpack) {
		t.Errorf("Validate() = %v, want %v", err, ErrEnvWithCopyOrUnpack)
	}
}

func TestStepValidate(t *testing.T) {
	s := Step{Run: "echo hi"}
	if err := s.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestStepValidate_ValidPlatformGroup(t *testing.T) {
	s := Step{Platform: "linux/arm64", Steps: []Step{{Run: "x"}}}
	if err := s.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestStepValidate_Empty(t *testing.T) {
	s := Step{}
	if err := s.Validate(); !errors.Is(err, ErrEmptyStep) {
		t.Errorf("Validate() = %v, want %v", err, ErrEmptyStep)
	}
}

func TestStepValidate_MutuallyExclusiveOps(t *testing.T) {
	s := Step{Run: "x", Copy: "y"}
	if err := s.Validate(); !errors.Is(err, ErrMutuallyExclusiveOps) {
		t.Errorf("Validate() = %v, want %v", err, ErrMutuallyExclusiveOps)
	}
}

func TestStepValidate_StepsWithoutPlatform(t *testing.T) {
	s := Step{Steps: []Step{{Run: "x"}}}
	if err := s.Validate(); !errors.Is(err, ErrStepsWithoutPlatform) {
		t.Errorf("Validate() = %v, want %v", err, ErrStepsWithoutPlatform)
	}
}

func TestStepValidate_PlatformWithOperation(t *testing.T) {
	s := Step{Run: "x", Platform: "linux/arm64", Steps: []Step{{Run: "y"}}}
	if err := s.Validate(); !errors.Is(err, ErrPlatformWithOperation) {
		t.Errorf("Validate() = %v, want %v", err, ErrPlatformWithOperation)
	}
}

func TestStepValidate_ShellWithCopy(t *testing.T) {
	s := Step{Copy: "a b", Shell: "sh"}
	if err := s.Validate(); !errors.Is(err, ErrShellWithCopyOrUnpack) {
		t.Errorf("Validate() = %v, want %v", err, ErrShellWithCopyOrUnpack)
	}
}

func TestStepValidate_EnvWithCopy(t *testing.T) {
	s := Step{Copy: "a b", Env: map[string]string{"K": "V"}}
	if err := s.Validate(); !errors.Is(err, ErrEnvWithCopyOrUnpack) {
		t.Errorf("Validate() = %v, want %v", err, ErrEnvWithCopyOrUnpack)
	}
}

func TestStepValidate_NestedPlatformGroup(t *testing.T) {
	s := Step{Platform: "linux/arm64", Steps: []Step{{Platform: "linux/amd64", Steps: []Step{{Run: "x"}}}}}
	if err := s.Validate(); !errors.Is(err, ErrNestedPlatformGroup) {
		t.Errorf("Validate() = %v, want %v", err, ErrNestedPlatformGroup)
	}
}
