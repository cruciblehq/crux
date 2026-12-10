package manifest

import (
	"bytes"
	"errors"
	"testing"

	"github.com/cruciblehq/crux/utils/codec"
	"github.com/cruciblehq/crux/utils/crex"
)

func validManifest() Manifest {
	return Manifest{
		Version: 0,
		Resource: Resource{
			Type:    TypeService,
			Name:    "cruciblehq/my-api",
			Version: "1.0.0",
		},
		Config: &Service{
			Recipe: Recipe{
				Stages: []Stage{
					{From: "img"},
				},
			},
			Entrypoint: []string{"/bin/app"},
		},
	}
}

func TestManifestValidate(t *testing.T) {
	m := validManifest()
	if err := m.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestManifestValidate_BadVersion(t *testing.T) {
	m := validManifest()
	m.Version = 1
	if err := m.Validate(); !errors.Is(err, ErrInvalidManifest) || crex.Reason(err) != "manifest version 1 is not supported" {
		t.Errorf("Validate() = %v, want %v for the version", err, ErrInvalidManifest)
	}
}

func TestManifestValidate_InvalidResource(t *testing.T) {
	m := validManifest()
	m.Resource.Name = ""
	if err := m.Validate(); !errors.Is(err, ErrInvalidManifest) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidManifest)
	}
}

func TestManifestValidate_NilConfig(t *testing.T) {
	m := validManifest()
	m.Config = nil
	if err := m.Validate(); !errors.Is(err, ErrInvalidManifest) || crex.Reason(err) != "the manifest has no service configuration" {
		t.Errorf("Validate() = %v, want %v for the missing configuration", err, ErrInvalidManifest)
	}
}

func TestManifestValidate_ConfigTypeMismatch(t *testing.T) {
	m := validManifest()
	m.Config = &Runtime{}
	if err := m.Validate(); !errors.Is(err, ErrInvalidManifest) || crex.Reason(err) != `configuration type *manifest.Runtime does not belong to resource type "service"` {
		t.Errorf("Validate() = %v, want %v for the configuration type", err, ErrInvalidManifest)
	}
}

func TestManifestValidate_ConfigValidationError(t *testing.T) {
	m := validManifest()
	m.Config = &Service{
		Recipe: Recipe{
			Stages: []Stage{
				{From: "img"},
			},
		},
	}
	if err := m.Validate(); !errors.Is(err, ErrInvalidManifest) || crex.Reason(err) != "the service has no entrypoint" {
		t.Errorf("Validate() = %v, want %v for the missing entrypoint", err, ErrInvalidManifest)
	}
}

func TestManifestRoundTripByType(t *testing.T) {
	cases := []struct {
		name   string
		typ    ResourceType
		config any
	}{
		{"machine", TypeMachine, &Machine{Agent: "4a57508c0e1f2d3b4a5c6d7e8f9a0b1c2d3e4f50"}},
		{"runtime", TypeRuntime, &Runtime{Recipe: Recipe{Stages: []Stage{{From: "img"}}}}},
		{"widget", TypeWidget, &Widget{Main: "index.js"}},
		{"template", TypeTemplate, &Template{}},
		{"blueprint", TypeBlueprint, &Blueprint{}},
		{"interface", TypeInterface, &Interface{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			checkManifestRoundTrip(t, c.typ, c.config)
		})
	}
}

func checkManifestRoundTrip(t *testing.T, typ ResourceType, config any) {
	t.Helper()
	m := Manifest{
		Version: 0,
		Resource: Resource{
			Type:    typ,
			Name:    "cruciblehq/thing",
			Version: "1.0.0",
		},
		Config: config,
	}
	if err := m.Validate(); err != nil {
		t.Fatalf("validate: %v", err)
	}
	var buf bytes.Buffer
	if err := Encode(&buf, &m); err != nil {
		t.Fatalf("encode: %v", err)
	}
	got, err := Decode(&buf)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if got.Resource.Type != typ {
		t.Fatalf("round-tripped type = %q, want %q", got.Resource.Type, typ)
	}
	if err := got.Validate(); err != nil {
		t.Fatalf("round-tripped invalid: %v", err)
	}
}

func TestManifestDecodeRejectsNonMap(t *testing.T) {
	if err := (&Manifest{}).Decode(&codec.Codec{}, "not a map"); !errors.Is(err, ErrInvalidManifest) {
		t.Fatalf("Manifest.Decode(non-map) = %v, want %v", err, ErrInvalidManifest)
	}
}

func TestManifestDecodeUnknownType(t *testing.T) {
	err := (&Manifest{}).Decode(codec.New("codec"), map[string]any{
		"resource": map[string]any{"type": "bogus/thing"},
	})
	if !errors.Is(err, ErrInvalidManifest) {
		t.Fatalf("Manifest.Decode(unknown type) = %v, want %v", err, ErrInvalidManifest)
	}
	const want = `resource type "bogus/thing" is not one of machine, runtime, service, interface, template, widget, or blueprint`
	if got := crex.Reason(err); got != want {
		t.Errorf("Reason() = %q, want %q", got, want)
	}
}
