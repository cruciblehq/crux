package manifest

import (
	"errors"
	"testing"
)

func TestRouteValidate(t *testing.T) {
	r := Route{
		Pattern: "/api",
		Service: "api",
	}
	if err := r.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestRouteValidate_BadPattern(t *testing.T) {
	r := Route{
		Pattern: "api",
		Service: "api",
	}
	if err := r.Validate(); !errors.Is(err, ErrInvalidRoutePattern) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidRoutePattern)
	}
}
