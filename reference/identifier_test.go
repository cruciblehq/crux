package reference

import (
	"errors"
	"testing"
)

func mustParseIdentifier(t *testing.T, s, contextType string) *Identifier {
	t.Helper()
	id, err := ParseIdentifier(s, contextType)
	if err != nil {
		t.Fatalf("unexpected error parsing %q: %v", s, err)
	}
	return id
}

func TestParseIdentifier_LocalFile(t *testing.T) {
	id, err := ParseIdentifier("file:dist/api.tar.zst", "service")
	if err != nil {
		t.Fatal(err)
	}
	if !id.IsLocal() || id.LocalPath() != "dist/api.tar.zst" || id.Name() != "" {
		t.Errorf("ParseIdentifier() = %q, want local file dist/api.tar.zst", id)
	}
}

func TestNewLocalIdentifier_InvalidType(t *testing.T) {
	if _, err := NewLocalIdentifier("Service", "/srv/api.tar.zst"); !errors.Is(err, ErrInvalidType) {
		t.Errorf("NewLocalIdentifier() = %v, want %v", err, ErrInvalidType)
	}
}

func TestParseIdentifier(t *testing.T) {
	id, err := ParseIdentifier("namespace/name", "template")
	if err != nil {
		t.Fatal(err)
	}

	if id.Type() != "template" {
		t.Errorf("expected type %q, got %q", "template", id.Type())
	}
	if id.Namespace() != "namespace" {
		t.Errorf("expected namespace %q, got %q", "namespace", id.Namespace())
	}
	if id.Name() != "name" {
		t.Errorf("expected name %q, got %q", "name", id.Name())
	}
}

func TestParseIdentifier_BareName(t *testing.T) {
	id, err := ParseIdentifier("widget", "template")
	if err != nil {
		t.Fatal(err)
	}

	if !id.Registry().IsZero() {
		t.Errorf("expected empty registry, got %q", id.Registry())
	}
	if id.Namespace() != "" {
		t.Errorf("expected empty namespace, got %q", id.Namespace())
	}
	if id.Name() != "widget" {
		t.Errorf("expected name %q, got %q", "widget", id.Name())
	}
}

func TestParseIdentifier_RegistryNamespaceName(t *testing.T) {
	id, err := ParseIdentifier("https://hub.example.com/namespace/name", "template")
	if err != nil {
		t.Fatal(err)
	}

	if id.Registry().String() != "https://hub.example.com" {
		t.Errorf("expected registry %q, got %q", "https://hub.example.com", id.Registry())
	}
	if id.Namespace() != "namespace" {
		t.Errorf("expected namespace %q, got %q", "namespace", id.Namespace())
	}
	if id.Name() != "name" {
		t.Errorf("expected name %q, got %q", "name", id.Name())
	}
}

func TestParseIdentifier_Error(t *testing.T) {
	_, err := ParseIdentifier("", "template")
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestIdentifier_WithDefaults(t *testing.T) {
	id, err := ParseIdentifier("widget", "template")
	if err != nil {
		t.Fatal(err)
	}

	if !id.Registry().IsZero() {
		t.Errorf("expected empty registry, got %q", id.Registry())
	}
	if id.Namespace() != "" {
		t.Errorf("expected empty namespace, got %q", id.Namespace())
	}

	resolved := id.WithDefaults(MustParseRegistry("https://hub.example.com"), "official")

	if resolved.Registry().String() != "https://hub.example.com" {
		t.Errorf("expected registry %q, got %q", "https://hub.example.com", resolved.Registry())
	}
	if resolved.Namespace() != "official" {
		t.Errorf("expected namespace %q, got %q", "official", resolved.Namespace())
	}

	if !id.Registry().IsZero() {
		t.Errorf("original registry should still be empty, got %q", id.Registry())
	}
	if id.Namespace() != "" {
		t.Errorf("original namespace should still be empty, got %q", id.Namespace())
	}
}

func TestIdentifier_WithDefaults_NoOverwrite(t *testing.T) {
	id, err := ParseIdentifier("https://hub.example.com/myteam/widget", "template")
	if err != nil {
		t.Fatal(err)
	}

	resolved := id.WithDefaults(MustParseRegistry("https://other.registry.com"), "other-namespace")

	if resolved.Registry().String() != "https://hub.example.com" {
		t.Errorf("expected registry %q, got %q", "https://hub.example.com", resolved.Registry())
	}
	if resolved.Namespace() != "myteam" {
		t.Errorf("expected namespace %q, got %q", "myteam", resolved.Namespace())
	}
}

func TestIdentifier_Path_NamespaceAndName(t *testing.T) {
	id := mustParseIdentifier(t, "namespace/name", "template")

	if id.Path() != "namespace/name" {
		t.Errorf("expected path %q, got %q", "namespace/name", id.Path())
	}
}

func TestIdentifier_Path_NameOnly(t *testing.T) {
	id := mustParseIdentifier(t, "widget", "template")

	if id.Path() != "widget" {
		t.Errorf("expected path %q, got %q", "widget", id.Path())
	}
}

func TestIdentifier_String_WithRegistry(t *testing.T) {
	id, err := ParseIdentifier("https://hub.example.com/namespace/name", "template")
	if err != nil {
		t.Fatal(err)
	}

	expected := "https://hub.example.com/namespace/name"
	if id.String() != expected {
		t.Errorf("expected string %q, got %q", expected, id.String())
	}
}

func TestIdentifier_String_WithoutRegistry(t *testing.T) {
	id := mustParseIdentifier(t, "namespace/name", "template")

	expected := "namespace/name"
	if id.String() != expected {
		t.Errorf("expected string %q, got %q", expected, id.String())
	}
}

func TestNewIdentifier(t *testing.T) {
	if _, err := NewIdentifier("service", MustParseRegistry("https://hub.example.com"), "acme", "api"); err != nil {
		t.Errorf("NewIdentifier() = %v, want nil", err)
	}
	if _, err := NewIdentifier("service", Registry{}, "", "api"); err != nil {
		t.Errorf("NewIdentifier() without registry and namespace = %v, want nil", err)
	}
	if _, err := NewIdentifier("", Registry{}, "acme", "api"); err != nil {
		t.Errorf("NewIdentifier() without type = %v, want nil, since any type will do", err)
	}
}

func TestNewIdentifier_Invalid(t *testing.T) {
	cases := [][3]string{
		{"Service", "acme", "api"},
		{"service", "Acme", "api"},
		{"service", "acme", ""},
		{"service", "acme", "api/v2"},
	}
	for _, c := range cases {
		if _, err := NewIdentifier(c[0], Registry{}, c[1], c[2]); !errors.Is(err, ErrInvalidIdentifier) {
			t.Errorf("NewIdentifier(%q) = %v, want %v", c, err, ErrInvalidIdentifier)
		}
	}
}

func TestParseIdentifier_RegistryWithPath(t *testing.T) {
	id, err := ParseIdentifier("http://localhost:8080/registry/acme/api", "service")
	if err != nil {
		t.Fatal(err)
	}
	if id.Registry().String() != "http://localhost:8080/registry" {
		t.Errorf("expected registry %q, got %q", "http://localhost:8080/registry", id.Registry())
	}
	if id.Namespace() != "acme" || id.Name() != "api" {
		t.Errorf("expected acme/api, got %s/%s", id.Namespace(), id.Name())
	}
}

func TestParseIdentifier_RegistryWithoutScheme(t *testing.T) {
	_, err := ParseIdentifier("hub.example.com/acme/api", "service")
	if !errors.Is(err, ErrInvalidIdentifier) {
		t.Errorf("ParseIdentifier() = %v, want %v", err, ErrInvalidIdentifier)
	}
}

func TestParseIdentifier_RegistryUnknownScheme(t *testing.T) {
	_, err := ParseIdentifier("ftp://hub.example.com/acme/api", "service")
	if !errors.Is(err, ErrInvalidRegistry) {
		t.Errorf("ParseIdentifier() = %v, want %v", err, ErrInvalidRegistry)
	}
}

func TestIdentifier_String_RoundTrip(t *testing.T) {
	for _, s := range []string{"api", "acme/api", "https://hub.example.com/acme/api", "http://localhost:8080/registry/acme/api"} {
		id, err := ParseIdentifier(s, "service")
		if err != nil {
			t.Fatal(err)
		}
		again, err := ParseIdentifier(id.String(), "service")
		if err != nil {
			t.Fatalf("ParseIdentifier(%q) = %v, want nil", id.String(), err)
		}
		if *again != *id {
			t.Errorf("ParseIdentifier(%q) = %+v, want %+v", id.String(), *again, *id)
		}
	}
}
