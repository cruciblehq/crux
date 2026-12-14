package cgroup

import (
	"errors"
	"testing"
)

func TestValidate(t *testing.T) {
	if err := Validate("/crux/worker"); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestValidateRelative(t *testing.T) {
	if err := Validate("crux/worker"); !errors.Is(err, ErrInvalidCgroup) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidCgroup)
	}
}

func TestValidateEscape(t *testing.T) {
	if err := Validate("/crux/../../etc"); !errors.Is(err, ErrInvalidCgroup) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidCgroup)
	}
}

func TestValidateRoot(t *testing.T) {
	if err := Validate("/"); !errors.Is(err, ErrInvalidCgroup) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidCgroup)
	}
}
