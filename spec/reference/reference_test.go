package reference

import (
	"errors"
	"testing"
)

func TestParse(t *testing.T) {
	ref, err := Parse("namespace/name 1.0.0", "template")
	if err != nil {
		t.Fatal(err)
	}

	if ref.Type() != "template" {
		t.Errorf("expected type %q, got %q", "template", ref.Type())
	}
	if ref.Namespace() != "namespace" {
		t.Errorf("expected namespace %q, got %q", "namespace", ref.Namespace())
	}
	if ref.Name() != "name" {
		t.Errorf("expected name %q, got %q", "name", ref.Name())
	}
}

func TestParse_BareName(t *testing.T) {
	ref, err := Parse("widget 1.0.0", "template")
	if err != nil {
		t.Fatal(err)
	}

	if ref.Namespace() != "" {
		t.Errorf("expected empty namespace, got %q", ref.Namespace())
	}
	if ref.Name() != "widget" {
		t.Errorf("expected name %q, got %q", "widget", ref.Name())
	}
}

func TestParse_RegistryNamespaceName(t *testing.T) {
	ref, err := Parse("https://hub.example.com/namespace/name 1.0.0", "template")
	if err != nil {
		t.Fatal(err)
	}

	if ref.Registry().String() != "https://hub.example.com" {
		t.Errorf("expected registry %q, got %q", "https://hub.example.com", ref.Registry())
	}
	if ref.Namespace() != "namespace" {
		t.Errorf("expected namespace %q, got %q", "namespace", ref.Namespace())
	}
	if ref.Name() != "name" {
		t.Errorf("expected name %q, got %q", "name", ref.Name())
	}
}

func TestParse_Error(t *testing.T) {
	_, err := Parse("", "template")
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestReference_WithDefaults(t *testing.T) {
	ref, err := Parse("widget 1.0.0", "template")
	if err != nil {
		t.Fatal(err)
	}

	if !ref.Registry().IsZero() {
		t.Errorf("expected empty registry, got %q", ref.Registry())
	}
	if ref.Namespace() != "" {
		t.Errorf("expected empty namespace, got %q", ref.Namespace())
	}

	resolved := ref.WithDefaults(MustParseRegistry("https://hub.example.com"), "official")

	if resolved.Registry().String() != "https://hub.example.com" {
		t.Errorf("expected registry %q, got %q", "https://hub.example.com", resolved.Registry())
	}
	if resolved.Namespace() != "official" {
		t.Errorf("expected namespace %q, got %q", "official", resolved.Namespace())
	}

	if !ref.Registry().IsZero() {
		t.Errorf("original registry should still be empty, got %q", ref.Registry())
	}
	if ref.Namespace() != "" {
		t.Errorf("original namespace should still be empty, got %q", ref.Namespace())
	}
}

func TestReference_WithDefaults_NoOverwrite(t *testing.T) {
	ref, err := Parse("https://hub.example.com/myteam/widget 1.0.0", "template")
	if err != nil {
		t.Fatal(err)
	}

	resolved := ref.WithDefaults(MustParseRegistry("https://other.registry.com"), "other-namespace")

	if resolved.Registry().String() != "https://hub.example.com" {
		t.Errorf("expected registry %q, got %q", "https://hub.example.com", resolved.Registry())
	}
	if resolved.Namespace() != "myteam" {
		t.Errorf("expected namespace %q, got %q", "myteam", resolved.Namespace())
	}
}

func TestReference_Version(t *testing.T) {
	ref, err := Parse("namespace/name 1.0.0", "template")
	if err != nil {
		t.Fatal(err)
	}

	if ref.Version() == nil {
		t.Fatal("expected version, got nil")
	}
}

func TestReference_Digest(t *testing.T) {
	ref, err := Parse("namespace/name 1.0.0 sha256:abcd1234", "template")
	if err != nil {
		t.Fatal(err)
	}

	if ref.Digest() == nil {
		t.Fatal("expected digest, got nil")
	}
}

func TestReference_IsFrozen_True(t *testing.T) {
	ref, err := Parse("namespace/name 1.0.0 sha256:abcd1234", "template")
	if err != nil {
		t.Fatal(err)
	}

	if !ref.IsFrozen() {
		t.Error("expected IsFrozen to be true")
	}
}

func TestReference_IsFrozen_False(t *testing.T) {
	ref, err := Parse("namespace/name 1.0.0", "template")
	if err != nil {
		t.Fatal(err)
	}

	if ref.IsFrozen() {
		t.Error("expected IsFrozen to be false")
	}
}

func TestReference_String_WithVersion(t *testing.T) {
	ref, err := Parse("namespace/name 1.0.0", "template")
	if err != nil {
		t.Fatal(err)
	}

	s := ref.String()
	if s == "" {
		t.Error("expected non-empty string")
	}
}

func TestReference_String_WithDigest(t *testing.T) {
	ref, err := Parse("namespace/name 1.0.0 sha256:abcd1234", "template")
	if err != nil {
		t.Fatal(err)
	}

	s := ref.String()
	if s == "" {
		t.Error("expected non-empty string")
	}
}

func TestNew_NilIdentifier(t *testing.T) {
	_, err := New(nil, "1.0.0", nil)
	if !errors.Is(err, ErrInvalidReference) || !errors.Is(err, ErrEmptyReference) {
		t.Errorf("New() = %v, want %v and %v", err, ErrInvalidReference, ErrEmptyReference)
	}
}

func TestNew_InvalidDigest(t *testing.T) {
	id, err := NewIdentifier("service", Registry{}, "acme", "api")
	if err != nil {
		t.Fatal(err)
	}
	_, err = New(id, "1.0.0", &Digest{Algorithm: "sha256"})
	if !errors.Is(err, ErrEmptyDigestHash) {
		t.Errorf("New() = %v, want %v", err, ErrEmptyDigestHash)
	}
}

func TestReference_String_RoundTrip(t *testing.T) {
	ref, err := Parse("https://hub.example.com/acme/api >=1.0.0 <2.0.0 sha256:abcd1234", "service")
	if err != nil {
		t.Fatal(err)
	}
	again, err := Parse(ref.String(), "service")
	if err != nil {
		t.Fatalf("Parse(%q) = %v, want nil", ref.String(), err)
	}
	if again.String() != ref.String() {
		t.Errorf("String() = %q, want %q", again.String(), ref.String())
	}
}
