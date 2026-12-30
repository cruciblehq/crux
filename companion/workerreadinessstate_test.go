package companion

import (
	"errors"
	"testing"
)

func TestWorkerReadinessStateString(t *testing.T) {
	if got := WorkerReadinessUnavailable.String(); got != "unavailable" {
		t.Errorf("String() = %q, want %q", got, "unavailable")
	}
}

func TestWorkerReadinessStateValidate(t *testing.T) {
	for _, s := range []WorkerReadinessState{WorkerReadinessStarting, WorkerReadinessReady, WorkerReadinessUnavailable, WorkerReadinessStopping} {
		if err := s.Validate(); err != nil {
			t.Errorf("Validate(%q) = %v, want nil", s, err)
		}
	}
}

func TestWorkerReadinessStateValidate_Unknown(t *testing.T) {
	if err := WorkerReadinessState("busy").Validate(); !errors.Is(err, ErrInvalidWorkerReadiness) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidWorkerReadiness)
	}
}
