package control

import (
	"errors"
	"testing"

	"github.com/cruciblehq/crux/companion"
	"github.com/cruciblehq/crux/manifest/bundle"
)

func validAssignment() Assignment {
	return Assignment{
		Identity: companion.WorkerIdentity{
			Blueprint: bundle.BlueprintID{Name: "acme/shop", Version: "1.0.0"},
			Service:   "api",
			Replica:   "api-1",
			Worker:    "main",
		},
		Cgroup: "/crux/worker",
	}
}

func TestAssignmentValidate(t *testing.T) {
	if err := validAssignment().Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestAssignmentValidate_InvalidIdentity(t *testing.T) {
	a := Assignment{Cgroup: "/crux/worker"}
	if err := a.Validate(); !errors.Is(err, ErrInvalidAssignment) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidAssignment)
	}
}

func TestAssignmentValidate_RelativeCgroup(t *testing.T) {
	a := validAssignment()
	a.Cgroup = "crux/worker"
	if err := a.Validate(); !errors.Is(err, ErrInvalidAssignment) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidAssignment)
	}
}

func TestAssignmentValidate_UncleanCgroup(t *testing.T) {
	a := validAssignment()
	a.Cgroup = "/crux/../worker"
	if err := a.Validate(); !errors.Is(err, ErrInvalidAssignment) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidAssignment)
	}
}

func TestAssignmentValidate_RootCgroup(t *testing.T) {
	a := validAssignment()
	a.Cgroup = "/"
	if err := a.Validate(); !errors.Is(err, ErrInvalidAssignment) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidAssignment)
	}
}

func TestAssignmentAdmits(t *testing.T) {
	tests := []struct {
		cgroup string
		want   bool
	}{
		{"/crux/worker/container", true},
		{"/crux/worker/container/child", true},
		{"/crux/worker", false},
		{"/crux/worker/companion", false},
		{"/crux/worker/companion/child", false},
		{"/crux/workers/container", false},
		{"/crux", false},
	}
	a := validAssignment()
	for _, tt := range tests {
		if got := a.Admits(tt.cgroup); got != tt.want {
			t.Errorf("Admits(%q) = %v, want %v", tt.cgroup, got, tt.want)
		}
	}
}
