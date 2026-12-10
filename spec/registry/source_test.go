package registry

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/cruciblehq/crux/spec/reference"
	"github.com/cruciblehq/crux/spec/registry/cache"
	"github.com/cruciblehq/crux/utils/archive"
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

func TestNewSource_MissingRegistry(t *testing.T) {
	if _, err := NewSource(reference.Registry{}, "acme", "/cache", nil); !errors.Is(err, ErrMissingRegistry) {
		t.Errorf("NewSource() = %v, want %v", err, ErrMissingRegistry)
	}
}

func TestNewSource_MissingNamespace(t *testing.T) {
	if _, err := NewSource(hub, "", "/cache", nil); !errors.Is(err, ErrMissingNamespace) {
		t.Errorf("NewSource() = %v, want %v", err, ErrMissingNamespace)
	}
}

func TestNewSource_MissingCache(t *testing.T) {
	if _, err := NewSource(hub, "acme", "", nil); !errors.Is(err, ErrMissingCache) {
		t.Errorf("NewSource() = %v, want %v", err, ErrMissingCache)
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

func TestSourcePull_LocalResourceRefused(t *testing.T) {
	src, err := NewSource(hub, "acme", t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	src = src.WithoutLocalResources()
	ref, err := src.Parse("service", "file:///srv/api.tar.zst")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := src.Pull(context.Background(), ref); !errors.Is(err, ErrUnsupportedLocalResource) {
		t.Errorf("Pull() = %v, want %v", err, ErrUnsupportedLocalResource)
	}
}

func TestSourceAdmit_RegistryResource(t *testing.T) {
	src, err := NewSource(hub, "acme", "/cache", nil)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := src.Parse("service", "api 1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	if err := src.WithoutLocalResources().Admit(ref); err != nil {
		t.Errorf("Admit() = %v, want nil", err)
	}
}

func testPackage(t *testing.T) []byte {
	t.Helper()
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "hello.txt"), []byte("world"), 0644); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := archive.Write(&buf, src, "", archive.Zstd); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func testPackageFile(t *testing.T, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "api.tar.zst")
	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

func testLocalRef(t *testing.T, src Source, path, digest string) *reference.Reference {
	t.Helper()
	s := fmt.Sprintf("file://%s", path)
	if digest != "" {
		s = fmt.Sprintf("%s %s", s, digest)
	}
	ref, err := src.Parse("service", s)
	if err != nil {
		t.Fatal(err)
	}
	return ref
}

func TestSourcePull_LocalFile(t *testing.T) {
	src, err := NewSource(hub, "acme", t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	data := testPackage(t)
	digest, err := reference.ComputeDigest(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	ref := testLocalRef(t, src, testPackageFile(t, data), "")

	result, err := src.Pull(context.Background(), ref)
	if err != nil {
		t.Fatalf("Pull() = %v, want nil", err)
	}
	if result.Digest != digest.String() {
		t.Errorf("Digest = %q, want %q", result.Digest, digest)
	}
	if result.Size != int64(len(data)) {
		t.Errorf("Size = %d, want %d", result.Size, len(data))
	}
	if result.Version != "" {
		t.Errorf("Version = %q, want empty", result.Version)
	}
	if want := fmt.Sprintf("%s %s", ref, digest); result.Reference != want {
		t.Errorf("Reference = %q, want %q", result.Reference, want)
	}
	got, err := os.ReadFile(filepath.Join(result.Extracted, "hello.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "world" {
		t.Errorf("hello.txt = %q, want %q", got, "world")
	}
}

func TestSourcePull_LocalFileWrongDigest(t *testing.T) {
	src, err := NewSource(hub, "acme", t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	wrong, err := reference.ComputeDigest(bytes.NewReader([]byte("other")))
	if err != nil {
		t.Fatal(err)
	}
	ref := testLocalRef(t, src, testPackageFile(t, testPackage(t)), wrong.String())

	if _, err := src.Pull(context.Background(), ref); !errors.Is(err, cache.ErrInvalidArchive) {
		t.Errorf("Pull() = %v, want %v", err, cache.ErrInvalidArchive)
	}
}

func TestSourcePull_LocalFileCached(t *testing.T) {
	cacheDir := t.TempDir()
	src, err := NewSource(hub, "acme", cacheDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	data := testPackage(t)
	digest, err := reference.ComputeDigest(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	c, err := cache.Open(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Put("", bytes.NewReader(data))
	c.Close()
	if err != nil {
		t.Fatal(err)
	}
	ref := testLocalRef(t, src, filepath.Join(t.TempDir(), "missing.tar.zst"), digest.String())

	result, err := src.Pull(context.Background(), ref)
	if err != nil {
		t.Fatalf("Pull() = %v, want nil", err)
	}
	if result.Digest != digest.String() {
		t.Errorf("Digest = %q, want %q", result.Digest, digest)
	}
	if _, err := os.Stat(filepath.Join(result.Extracted, "hello.txt")); err != nil {
		t.Errorf("extracted hello.txt stat = %v, want nil", err)
	}
}
