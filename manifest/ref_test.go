package manifest

import (
	"errors"
	"testing"
)

func TestRefValidate(t *testing.T) {
	r := Ref{Ref: "ns/name 1.0.0"}
	if err := r.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestRefValidate_ValidWithID(t *testing.T) {
	r := Ref{
		ID:  "svc",
		Ref: "ns/name 1.0.0",
	}
	if err := r.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestRefValidate_ValidLocalFile(t *testing.T) {
	r := Ref{
		ID:  "svc",
		Ref: "file:dist/svc.tar.zst",
	}
	if err := r.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestRefValidate_BadID(t *testing.T) {
	r := Ref{
		ID:  "Bad",
		Ref: "ns/name 1.0.0",
	}
	if err := r.Validate(); !errors.Is(err, ErrInvalidRef) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidRef)
	}
}

func TestRefValidate_MissingTarget(t *testing.T) {
	r := Ref{Ref: ""}
	if err := r.Validate(); !errors.Is(err, ErrInvalidRef) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidRef)
	}
}

func TestRefValidate_BadArgKey(t *testing.T) {
	r := Ref{
		Ref: "ns/name 1.0.0",
		Args: Args{
			"Bad-Key": "v",
		},
	}
	if err := r.Validate(); !errors.Is(err, ErrInvalidRef) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidRef)
	}
}

func TestRefValidateServiceNoID(t *testing.T) {
	r := Ref{Ref: "ns/api 1.0.0"}
	if err := r.validateService(); !errors.Is(err, ErrInvalidService) {
		t.Errorf("validateService() = %v, want %v", err, ErrInvalidService)
	}
}

func TestRefValidateServiceNotAService(t *testing.T) {
	r := Ref{ID: "api", Ref: "widget ns/api 1.0.0"}
	if err := r.validateService(); !errors.Is(err, ErrInvalidService) {
		t.Errorf("validateService() = %v, want %v", err, ErrInvalidService)
	}
}

func TestValidateServiceIDUniqueness(t *testing.T) {
	if err := validateServiceIDUniqueness([]string{"api", "web"}); err != nil {
		t.Errorf("validateServiceIDUniqueness() = %v, want nil", err)
	}
	if err := validateServiceIDUniqueness([]string{"api", "api"}); !errors.Is(err, ErrInvalidService) {
		t.Errorf("validateServiceIDUniqueness() = %v, want %v", err, ErrInvalidService)
	}
}
