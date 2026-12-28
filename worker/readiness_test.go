package worker

import (
	"errors"
	"testing"
)

func TestReadinessValidate(t *testing.T) {
	for _, s := range []ReadinessState{ReadinessReady, ReadinessUnavailable, ReadinessStopping} {
		if err := (Readiness{State: s}).Validate(); err != nil {
			t.Errorf("Validate(%q) = %v, want nil", s, err)
		}
	}
}

func TestReadinessValidate_Starting(t *testing.T) {
	if err := (Readiness{}).Validate(); !errors.Is(err, ErrInvalidReadiness) {
		t.Errorf("Validate() = %v, want %v, since a worker cannot report that it is starting", err, ErrInvalidReadiness)
	}
}

func TestReadinessValidate_Unknown(t *testing.T) {
	if err := (Readiness{State: "busy"}).Validate(); !errors.Is(err, ErrInvalidReadiness) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidReadiness)
	}
}
