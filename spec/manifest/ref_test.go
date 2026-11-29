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
	r := Ref{ID: "svc", Ref: "ns/name 1.0.0"}
	if err := r.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestRefValidate_ValidLocalFile(t *testing.T) {
	r := Ref{ID: "svc", Ref: "file:dist/svc.tar.zst"}
	if err := r.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestRefValidate_BadID(t *testing.T) {
	r := Ref{ID: "Bad", Ref: "ns/name 1.0.0"}
	if err := r.Validate(); !errors.Is(err, ErrInvalidRefID) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidRefID)
	}
}

func TestRefValidate_MissingTarget(t *testing.T) {
	r := Ref{Ref: ""}
	if err := r.Validate(); !errors.Is(err, ErrMissingRefTarget) {
		t.Errorf("Validate() = %v, want %v", err, ErrMissingRefTarget)
	}
}

func TestRefValidate_BadArgKey(t *testing.T) {
	r := Ref{Ref: "ns/name 1.0.0", Args: Args{"Bad-Key": "v"}}
	if err := r.Validate(); !errors.Is(err, ErrInvalidArgKey) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidArgKey)
	}
}

func TestValidateServices(t *testing.T) {
	services := []Ref{{ID: "api", Ref: "ns/api 1.0.0"}, {ID: "web", Ref: "file:dist/web.tar.zst"}}
	if err := ValidateServices(services); err != nil {
		t.Errorf("ValidateServices() = %v, want nil", err)
	}
}

func TestValidateServices_NoID(t *testing.T) {
	services := []Ref{{Ref: "ns/api 1.0.0"}}
	if err := ValidateServices(services); !errors.Is(err, ErrMissingServiceID) {
		t.Errorf("ValidateServices() = %v, want %v", err, ErrMissingServiceID)
	}
}

func TestValidateServices_DuplicateID(t *testing.T) {
	services := []Ref{{ID: "api", Ref: "ns/api 1.0.0"}, {ID: "api", Ref: "ns/api 2.0.0"}}
	if err := ValidateServices(services); !errors.Is(err, ErrDuplicateServiceID) {
		t.Errorf("ValidateServices() = %v, want %v", err, ErrDuplicateServiceID)
	}
}

func TestValidateServices_NotAService(t *testing.T) {
	services := []Ref{{ID: "api", Ref: "widget ns/api 1.0.0"}}
	if err := ValidateServices(services); !errors.Is(err, ErrInvalidRef) {
		t.Errorf("ValidateServices() = %v, want %v", err, ErrInvalidRef)
	}
}
