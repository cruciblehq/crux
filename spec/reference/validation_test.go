package reference

import (
	"errors"
	"strings"
	"testing"
)

func TestValidateType(t *testing.T) {
	if err := ValidateType("service"); err != nil {
		t.Errorf("ValidateType(%q) = %v, want nil", "service", err)
	}
}

func TestValidateType_Empty(t *testing.T) {
	if err := ValidateType(""); !errors.Is(err, ErrInvalidType) {
		t.Errorf("ValidateType(%q) = %v, want %v", "", err, ErrInvalidType)
	}
}

func TestValidateType_NotLowercaseLetters(t *testing.T) {
	if err := ValidateType("my-type"); !errors.Is(err, ErrInvalidType) {
		t.Errorf("ValidateType(%q) = %v, want %v", "my-type", err, ErrInvalidType)
	}
}

func TestValidateNamespace(t *testing.T) {
	for _, s := range []string{"a", "acme", "my-team-2", strings.Repeat("a", maxNameLength)} {
		if err := ValidateNamespace(s); err != nil {
			t.Errorf("ValidateNamespace(%q) = %v, want nil", s, err)
		}
	}
}

func TestValidateNamespace_Invalid(t *testing.T) {
	for _, s := range []string{"", "1acme", "Acme", "my--team", "-acme", "acme-", "my_team", strings.Repeat("a", maxNameLength+1)} {
		if err := ValidateNamespace(s); !errors.Is(err, ErrInvalidNamespace) {
			t.Errorf("ValidateNamespace(%q) = %v, want %v", s, err, ErrInvalidNamespace)
		}
	}
}

func TestValidateName(t *testing.T) {
	for _, s := range []string{"a", "shop", "my-shop-2", strings.Repeat("a", maxNameLength)} {
		if err := ValidateName(s); err != nil {
			t.Errorf("ValidateName(%q) = %v, want nil", s, err)
		}
	}
}

func TestValidateName_Invalid(t *testing.T) {
	for _, s := range []string{"", "1api", "Shop", "my--shop", "-shop", "shop-", "my_shop", strings.Repeat("a", maxNameLength+1)} {
		if err := ValidateName(s); !errors.Is(err, ErrInvalidName) {
			t.Errorf("ValidateName(%q) = %v, want %v", s, err, ErrInvalidName)
		}
	}
}
