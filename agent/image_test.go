package agent

import (
	"errors"
	"testing"
)

func TestImageValidate(t *testing.T) {
	if err := (Image{ID: "sha256:aaa"}).Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestImageValidateNoID(t *testing.T) {
	if err := (Image{}).Validate(); !errors.Is(err, ErrInvalidImage) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidImage)
	}
}
