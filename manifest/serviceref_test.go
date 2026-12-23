package manifest

import (
	"errors"
	"testing"
)

func TestServiceRefValidate(t *testing.T) {
	s := ServiceRef{
		Ref: Ref{
			ID:  "app",
			Ref: "ns/app 1.0.0",
		},
		Bindings: map[string]Binding{
			"db": {Service: "database"},
		},
	}
	if err := s.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestServiceRefValidate_InvalidRef(t *testing.T) {
	s := ServiceRef{
		Ref: Ref{Ref: ""},
	}
	if err := s.Validate(); !errors.Is(err, ErrInvalidRef) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidRef)
	}
}

func TestServiceRefValidate_BadBindingName(t *testing.T) {
	s := ServiceRef{
		Ref: Ref{ID: "app", Ref: "ns/name 1.0.0"},
		Bindings: map[string]Binding{
			"DB": {Service: "database"},
		},
	}
	if err := s.Validate(); !errors.Is(err, ErrInvalidRef) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidRef)
	}
}

func TestServiceRefValidate_BadBindingTarget(t *testing.T) {
	s := ServiceRef{
		Ref: Ref{ID: "app", Ref: "ns/name 1.0.0"},
		Bindings: map[string]Binding{
			"db": {Service: "Database"},
		},
	}
	if err := s.Validate(); !errors.Is(err, ErrInvalidRef) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidRef)
	}
}
