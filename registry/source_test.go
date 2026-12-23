package registry

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/cruciblehq/crux/archive"
	"github.com/cruciblehq/crux/reference"
	"github.com/cruciblehq/crux/registry/cache"
)

var hub = reference.MustParseRegistry("https://hub.example.com")

func testSource(t *testing.T, reg reference.Registry, cacheDir string) Source {
	t.Helper()
	src, err := NewSource(reg, "acme", cacheDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	return src
}

func TestNewSource(t *testing.T) {
	src := testSource(t, hub, "/cache")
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
	src := testSource(t, hub, "/cache")
	ref, err := src.Parse("service", "api 1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	if ref.Registry() != hub || ref.Namespace() != "acme" {
		t.Errorf("Parse() = %q, want the source's registry and namespace", ref)
	}
}

func TestSourcePull_LocalResourceRefused(t *testing.T) {
	src := testSource(t, hub, t.TempDir())
	src = src.WithoutLocalResources()
	ref, err := src.Parse("service", "file:///srv/api.tar.zst")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := src.Pull(context.Background(), ref); !errors.Is(err, ErrUnsupportedLocalResource) {
		t.Errorf("Pull() = %v, want %v", err, ErrUnsupportedLocalResource)
	}
}

func TestSourceReadResource(t *testing.T) {
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		w.Write([]byte(`{"namespace":"acme","name":"api","type":"service","description":"","latest_version":null,"release_count":0,"created_at":1,"updated_at":1}`))
	}))
	t.Cleanup(srv.Close)

	src := testSource(t, reference.MustParseRegistry(srv.URL), t.TempDir())
	ref, err := src.Parse("interface", "api ^1.0")
	if err != nil {
		t.Fatal(err)
	}
	res, err := src.ReadResource(context.Background(), ref)
	if err != nil {
		t.Fatalf("ReadResource() = %v, want nil", err)
	}
	if path != ResourcePath("acme", "api") {
		t.Errorf("path = %q, want %q", path, ResourcePath("acme", "api"))
	}
	if res.Type != "service" {
		t.Errorf("Type = %q, want %q", res.Type, "service")
	}
}

func TestSourceReadResource_Local(t *testing.T) {
	src := testSource(t, hub, t.TempDir())
	ref, err := src.Parse("service", "file:///srv/api.tar.zst")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := src.ReadResource(context.Background(), ref); !errors.Is(err, ErrUnsupportedLocalResource) {
		t.Errorf("ReadResource() = %v, want %v", err, ErrUnsupportedLocalResource)
	}
}

func TestSourceAdmit_RegistryResource(t *testing.T) {
	src := testSource(t, hub, "/cache")
	ref, err := src.Parse("service", "api 1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	if err := src.WithoutLocalResources().Admit(ref); err != nil {
		t.Errorf("Admit() = %v, want nil", err)
	}
}

func testBundle(t *testing.T) []byte {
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

func testBundleFile(t *testing.T, data []byte) string {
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
	src := testSource(t, hub, t.TempDir())
	data := testBundle(t)
	digest, err := reference.ComputeDigest(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	ref := testLocalRef(t, src, testBundleFile(t, data), "")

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
	src := testSource(t, hub, t.TempDir())
	wrong, err := reference.ComputeDigest(bytes.NewReader([]byte("other")))
	if err != nil {
		t.Fatal(err)
	}
	ref := testLocalRef(t, src, testBundleFile(t, testBundle(t)), wrong.String())

	if _, err := src.Pull(context.Background(), ref); !errors.Is(err, cache.ErrInvalidArchive) {
		t.Errorf("Pull() = %v, want %v", err, cache.ErrInvalidArchive)
	}
}

func TestSourcePull_LocalFileCached(t *testing.T) {
	cacheDir := t.TempDir()
	src := testSource(t, hub, cacheDir)
	data := testBundle(t)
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
