package manifest

import (
	"errors"
	"testing"
)

func TestResourceValidate(t *testing.T) {
	r := Resource{Type: TypeService, Name: "cruciblehq/my-api", Version: "1.0.0"}
	if err := r.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestResourceValidate_InvalidType(t *testing.T) {
	r := Resource{Type: "", Name: "cruciblehq/my-api", Version: "1.0.0"}
	if err := r.Validate(); !errors.Is(err, ErrInvalidResource) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidResource)
	}
}

func TestResourceValidate_MissingName(t *testing.T) {
	r := Resource{Type: TypeService, Version: "1.0.0"}
	if err := r.Validate(); !errors.Is(err, ErrMissingName) {
		t.Errorf("Validate() = %v, want %v", err, ErrMissingName)
	}
}

func TestResourceValidate_MissingVersion(t *testing.T) {
	r := Resource{Type: TypeService, Name: "cruciblehq/my-api"}
	if err := r.Validate(); !errors.Is(err, ErrMissingVersion) {
		t.Errorf("Validate() = %v, want %v", err, ErrMissingVersion)
	}
}

func TestResourceValidate_InvalidVersion(t *testing.T) {
	r := Resource{Type: TypeService, Name: "cruciblehq/my-api", Version: "1.0"}
	if err := r.Validate(); !errors.Is(err, ErrInvalidResource) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidResource)
	}
}

func TestResourceValidate_NonCanonicalVersion(t *testing.T) {
	r := Resource{Type: TypeService, Name: "cruciblehq/my-api", Version: "v1.0.0+build.1"}
	if err := r.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}
