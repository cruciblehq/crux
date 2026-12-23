package reference

import (
	"errors"
	"testing"

	"github.com/cruciblehq/crux/crex"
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

func TestNew_InvalidDigest(t *testing.T) {
	version, err := ParseVersion("1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	id, err := NewIdentifier("service", Registry{}, "acme", "api")
	if err != nil {
		t.Fatal(err)
	}
	_, err = New(id, version.Constraint(), &Digest{Algorithm: "sha256"})
	if !errors.Is(err, ErrInvalidReference) || crex.Reason(err) != `digest "sha256:" has no hash` {
		t.Errorf("New() = %v, want %v for the missing hash", err, ErrInvalidReference)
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

func TestParse_LocalFile(t *testing.T) {
	ref, err := Parse("file:dist/api.tar.zst", "service")
	if err != nil {
		t.Fatal(err)
	}
	if !ref.IsLocal() || ref.LocalPath() != "dist/api.tar.zst" {
		t.Errorf("LocalPath() = %q, want %q", ref.LocalPath(), "dist/api.tar.zst")
	}
	if ref.Version() != nil || ref.IsFrozen() {
		t.Errorf("Parse() = %q, want no version and no digest", ref)
	}
}

func TestParse_LocalFileWithTypeAndDigest(t *testing.T) {
	ref, err := Parse("service file:///srv/api.tar.zst sha256:abcd1234", "service")
	if err != nil {
		t.Fatal(err)
	}
	if ref.LocalPath() != "/srv/api.tar.zst" || !ref.IsFrozen() {
		t.Errorf("Parse() = %q, want local file /srv/api.tar.zst frozen", ref)
	}
}

func TestParse_LocalFileLooksLikeDigest(t *testing.T) {
	ref, err := Parse("file:cafe", "service")
	if err != nil {
		t.Fatal(err)
	}
	if ref.LocalPath() != "cafe" {
		t.Errorf("LocalPath() = %q, want %q", ref.LocalPath(), "cafe")
	}
}

func TestParse_LocalFileWithVersion(t *testing.T) {
	_, err := Parse("file:dist/api.tar.zst 1.0.0", "service")
	if !errors.Is(err, ErrInvalidReference) {
		t.Errorf("Parse() = %v, want %v", err, ErrInvalidReference)
	}
}

func testLocalIdentifier(t *testing.T) Identifier {
	t.Helper()
	id, err := NewLocalIdentifier("service", "/srv/api.tar.zst")
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestNew_LocalFile(t *testing.T) {
	ref, err := New(testLocalIdentifier(t), nil, &Digest{
		Algorithm: "sha256",
		Hash:      "abcd1234",
	})
	if err != nil {
		t.Fatal(err)
	}
	if ref.String() != "file:///srv/api.tar.zst sha256:abcd1234" {
		t.Errorf("String() = %q, want %q", ref.String(), "file:///srv/api.tar.zst sha256:abcd1234")
	}
}

func TestNew_LocalFileWithVersion(t *testing.T) {
	version, err := ParseVersion("1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New(testLocalIdentifier(t), version.Constraint(), nil); !errors.Is(err, ErrInvalidReference) {
		t.Errorf("New() = %v, want %v", err, ErrInvalidReference)
	}
}

func TestVersionConstraint(t *testing.T) {
	version, err := ParseVersion("v1.2.3-rc.1+build.7")
	if err != nil {
		t.Fatal(err)
	}
	if got := version.Constraint().String(); got != "=1.2.3-rc.1" {
		t.Errorf("Constraint() = %q, want %q", got, "=1.2.3-rc.1")
	}
}

func TestReference_Resolve(t *testing.T) {
	ref, err := Parse("file:../api.tar.zst", "service")
	if err != nil {
		t.Fatal(err)
	}
	if got := ref.Resolve("/work/blueprint").LocalPath(); got != "/work/api.tar.zst" {
		t.Errorf("Resolve().LocalPath() = %q, want %q", got, "/work/api.tar.zst")
	}
}

func TestReference_ResolveAbsolute(t *testing.T) {
	ref, err := Parse("file:///srv/api.tar.zst", "service")
	if err != nil {
		t.Fatal(err)
	}
	if got := ref.Resolve("/work").LocalPath(); got != "/srv/api.tar.zst" {
		t.Errorf("Resolve().LocalPath() = %q, want %q", got, "/srv/api.tar.zst")
	}
}

func TestReference_WithDefaultsLocalFile(t *testing.T) {
	ref, err := Parse("file:api.tar.zst", "service")
	if err != nil {
		t.Fatal(err)
	}
	got := ref.WithDefaults(MustParseRegistry("https://hub.example.com"), "acme")
	if !got.Registry().IsZero() || got.Namespace() != "" {
		t.Errorf("WithDefaults() = %q, want the local file unchanged", got)
	}
}

func TestReference_String_RoundTripLocalFile(t *testing.T) {
	ref, err := Parse("file:my%20dist/api.tar.zst sha256:abcd1234", "service")
	if err != nil {
		t.Fatal(err)
	}
	again, err := Parse(ref.String(), "service")
	if err != nil {
		t.Fatalf("Parse(%q) = %v, want nil", ref.String(), err)
	}
	if again.LocalPath() != "my dist/api.tar.zst" || again.String() != ref.String() {
		t.Errorf("Parse(%q) = %q, want %q", ref.String(), again, ref)
	}
}
