package manifest

import (
	"errors"
	"testing"
)

func TestStateValidate(t *testing.T) {
	s := State{
		Version: StateVersion,
		Instances: []InstanceRecord{
			{ID: "i", Image: "img", Provider: "local", Compute: "c"},
		},
		Volumes: []VolumeRecord{
			{ID: "v", Service: "s"},
		},
	}
	if err := s.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestStateValidate_EmptyValid(t *testing.T) {
	s := State{Version: StateVersion}
	if err := s.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestStateValidate_BadVersion(t *testing.T) {
	s := State{Version: StateVersion + 1}
	if err := s.Validate(); !errors.Is(err, ErrInvalidState) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidState)
	}
}

func TestStateValidate_InstanceMissingField(t *testing.T) {
	s := State{
		Version: StateVersion,
		Instances: []InstanceRecord{
			{ID: "i"},
		},
	}
	if err := s.Validate(); !errors.Is(err, ErrInvalidState) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidState)
	}
}

func TestStateValidate_VolumeMissingField(t *testing.T) {
	s := State{
		Version: StateVersion,
		Volumes: []VolumeRecord{
			{ID: "v"},
		},
	}
	if err := s.Validate(); !errors.Is(err, ErrInvalidState) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidState)
	}
}
