package registry

import (
	"errors"
	"testing"

	"github.com/cruciblehq/spec/reference"
)

var hub = reference.MustParseRegistry("https://hub.example.com")

func TestNewSource(t *testing.T) {
	src, err := NewSource(hub, "acme", "/cache", nil)
	if err != nil {
		t.Fatalf("NewSource() = %v, want nil", err)
	}
	if src.Registry() != hub {
		t.Errorf("Registry() = %q, want %q", src.Registry(), hub)
	}
}

func TestNewSource_Missing(t *testing.T) {
	cases := []struct {
		registry  reference.Registry
		namespace string
		cache     string
	}{
		{reference.Registry{}, "acme", "/cache"},
		{hub, "", "/cache"},
		{hub, "acme", ""},
	}
	for _, c := range cases {
		if _, err := NewSource(c.registry, c.namespace, c.cache, nil); !errors.Is(err, ErrMissingOption) {
			t.Errorf("NewSource(%+v) = %v, want %v", c, err, ErrMissingOption)
		}
	}
}

func TestSourceParse(t *testing.T) {
	src, err := NewSource(hub, "acme", "/cache", nil)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := src.Parse("service", "api 1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	if ref.Registry() != hub || ref.Namespace() != "acme" {
		t.Errorf("Parse() = %q, want the source's registry and namespace", ref)
	}
}
