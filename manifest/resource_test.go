package manifest

import (
	"errors"
	"testing"

	"github.com/cruciblehq/crux/utils/crex"
)

func TestResourceValidate_MissingNameReason(t *testing.T) {
	r := Resource{
		Type:    TypeService,
		Version: "1.0.0",
	}
	err := r.Validate()
	if !errors.Is(err, ErrInvalidResource) {
		t.Fatalf("Validate() = %v, want %v", err, ErrInvalidResource)
	}
	const want = "the resource has no name"
	if got := crex.Reason(err); got != want {
		t.Errorf("Reason() = %q, want %q", got, want)
	}
}

func TestResourceValidate_InvalidVersionReason(t *testing.T) {
	r := Resource{
		Type:    TypeService,
		Name:    "acme/api",
		Version: "1.x",
	}
	const want = `version "1.x" is not three numbers in the form major.minor.patch`
	if got := crex.Reason(r.Validate()); got != want {
		t.Errorf("Reason() = %q, want %q", got, want)
	}
}

func TestResourceValidate(t *testing.T) {
	r := Resource{
		Type:    TypeService,
		Name:    "cruciblehq/my-api",
		Version: "1.0.0",
	}
	if err := r.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestResourceValidate_InvalidType(t *testing.T) {
	r := Resource{
		Type:    "",
		Name:    "cruciblehq/my-api",
		Version: "1.0.0",
	}
	if err := r.Validate(); !errors.Is(err, ErrInvalidResource) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidResource)
	}
}

func TestResourceValidate_MissingVersion(t *testing.T) {
	r := Resource{
		Type: TypeService,
		Name: "cruciblehq/my-api",
	}
	const want = "the resource has no version"
	if got := crex.Reason(r.Validate()); got != want {
		t.Errorf("Reason() = %q, want %q", got, want)
	}
}

func TestResourceValidate_InvalidVersion(t *testing.T) {
	r := Resource{
		Type:    TypeService,
		Name:    "cruciblehq/my-api",
		Version: "1.0",
	}
	if err := r.Validate(); !errors.Is(err, ErrInvalidResource) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidResource)
	}
}

func TestResourceValidate_NonCanonicalVersion(t *testing.T) {
	r := Resource{
		Type:    TypeService,
		Name:    "cruciblehq/my-api",
		Version: "v1.0.0+build.1",
	}
	if err := r.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}
