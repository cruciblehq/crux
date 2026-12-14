package manifest

import (
	"errors"
	"testing"

	"github.com/cruciblehq/crux/utils/crex"
)

func TestValidateServices_UnboundedVersionReason(t *testing.T) {
	services := []Ref{
		{ID: "api", Ref: "acme/api >=1.0.0"},
	}
	const want = `version constraint ">=1.0.0" has no upper bound, such as <2.0.0 (at service "api")`
	if got := crex.Reason(ValidateServices(services)); got != want {
		t.Errorf("Reason() = %q, want %q", got, want)
	}
}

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

func TestValidateServices(t *testing.T) {
	services := []Ref{
		{ID: "api", Ref: "ns/api 1.0.0"},
		{ID: "web", Ref: "file:dist/web.tar.zst"},
	}
	if err := ValidateServices(services); err != nil {
		t.Errorf("ValidateServices() = %v, want nil", err)
	}
}

func TestValidateServices_NoID(t *testing.T) {
	services := []Ref{
		{Ref: "ns/api 1.0.0"},
	}
	if err := ValidateServices(services); !errors.Is(err, ErrInvalidService) {
		t.Errorf("ValidateServices() = %v, want %v", err, ErrInvalidService)
	}
}

func TestValidateServices_DuplicateID(t *testing.T) {
	services := []Ref{
		{ID: "api", Ref: "ns/api 1.0.0"},
		{ID: "api", Ref: "ns/api 2.0.0"},
	}
	if err := ValidateServices(services); !errors.Is(err, ErrInvalidService) {
		t.Errorf("ValidateServices() = %v, want %v", err, ErrInvalidService)
	}
}

func TestValidateServices_NotAService(t *testing.T) {
	services := []Ref{
		{ID: "api", Ref: "widget ns/api 1.0.0"},
	}
	if err := ValidateServices(services); !errors.Is(err, ErrInvalidService) {
		t.Errorf("ValidateServices() = %v, want %v", err, ErrInvalidService)
	}
}
