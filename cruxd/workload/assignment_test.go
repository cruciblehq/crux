package workload

import (
	"errors"
	"testing"
)

func TestAssignmentValidate(t *testing.T) {
	a := assignment{
		Identity: testIdentity(),
		Cgroup:   "/crux/worker",
	}
	if err := a.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestAssignmentValidate_InvalidIdentity(t *testing.T) {
	a := assignment{Cgroup: "/crux/worker"}
	if err := a.Validate(); !errors.Is(err, ErrInvalidAssignment) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidAssignment)
	}
}

func TestAssignmentValidate_RelativeCgroup(t *testing.T) {
	a := assignment{
		Identity: testIdentity(),
		Cgroup:   "crux/worker",
	}
	if err := a.Validate(); !errors.Is(err, ErrInvalidAssignment) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidAssignment)
	}
}

func TestAssignmentValidate_UncleanCgroup(t *testing.T) {
	a := assignment{
		Identity: testIdentity(),
		Cgroup:   "/crux/../worker",
	}
	if err := a.Validate(); !errors.Is(err, ErrInvalidAssignment) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidAssignment)
	}
}

func TestAssignmentValidate_RootCgroup(t *testing.T) {
	a := assignment{
		Identity: testIdentity(),
		Cgroup:   "/",
	}
	if err := a.Validate(); !errors.Is(err, ErrInvalidAssignment) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidAssignment)
	}
}
