package companion

import (
	"errors"
	"testing"
)

func TestWorkerReadinessValidate(t *testing.T) {
	for _, s := range []WorkerReadinessState{WorkerReadinessReady, WorkerReadinessUnavailable, WorkerReadinessStopping} {
		if err := (WorkerReadiness{State: s}).Validate(); err != nil {
			t.Errorf("Validate(%q) = %v, want nil", s, err)
		}
	}
}

func TestWorkerReadinessValidate_Starting(t *testing.T) {
	if err := (WorkerReadiness{}).Validate(); !errors.Is(err, ErrInvalidWorkerReadiness) {
		t.Errorf("Validate() = %v, want %v, since a worker cannot report that it is starting", err, ErrInvalidWorkerReadiness)
	}
}

func TestWorkerReadinessValidate_Unknown(t *testing.T) {
	if err := (WorkerReadiness{State: "busy"}).Validate(); !errors.Is(err, ErrInvalidWorkerReadiness) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidWorkerReadiness)
	}
}
