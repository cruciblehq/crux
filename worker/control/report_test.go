package control

import (
	"errors"
	"testing"

	"github.com/cruciblehq/crux/worker"
)

func TestReportValidate(t *testing.T) {
	r := Report{
		Cgroup: "/crux/worker/container",
		Readiness: worker.Readiness{
			State: worker.ReadinessReady,
		},
	}
	if err := r.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestReportValidate_NoState(t *testing.T) {
	r := Report{Cgroup: "/crux/worker/container"}
	if err := r.Validate(); !errors.Is(err, ErrInvalidReport) || !errors.Is(err, worker.ErrInvalidReadiness) {
		t.Errorf("Validate() = %v, want %v from %v", err, ErrInvalidReport, worker.ErrInvalidReadiness)
	}
}

func TestReportValidate_RelativeCgroup(t *testing.T) {
	r := Report{Cgroup: "crux/worker/container"}
	if err := r.Validate(); !errors.Is(err, ErrInvalidReport) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidReport)
	}
}
