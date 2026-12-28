package worker

import (
	"errors"
	"testing"
)

func TestReadinessStateValidate(t *testing.T) {
	for _, s := range []ReadinessState{ReadinessStarting, ReadinessReady, ReadinessUnavailable, ReadinessStopping} {
		if err := s.Validate(); err != nil {
			t.Errorf("Validate(%q) = %v, want nil", s, err)
		}
	}
}

func TestReadinessStateValidate_Unknown(t *testing.T) {
	if err := ReadinessState("busy").Validate(); !errors.Is(err, ErrInvalidReadiness) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidReadiness)
	}
}
