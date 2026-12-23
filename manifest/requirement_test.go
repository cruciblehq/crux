package manifest

import (
	"errors"
	"testing"

	"github.com/cruciblehq/crux/crex"
)

func TestRequirementValidate(t *testing.T) {
	r := Requirement{
		Ref:         "ns/db ^1.0",
		Description: "Stores orders.",
	}
	if err := r.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestRequirementValidateNoVersion(t *testing.T) {
	r := Requirement{
		Ref:         "ns/db",
		Description: "Stores orders.",
	}
	err := r.Validate()
	if !errors.Is(err, ErrInvalidRequirement) {
		t.Fatalf("Validate() = %v, want %v", err, ErrInvalidRequirement)
	}
	if got, want := crex.Reason(err), `reference "ns/db" has no version`; got != want {
		t.Errorf("reason = %q, want %q", got, want)
	}
}

func TestRequirementValidateNoDescription(t *testing.T) {
	r := Requirement{
		Ref: "ns/db ^1.0",
	}
	if err := r.Validate(); !errors.Is(err, ErrInvalidRequirement) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidRequirement)
	}
}
