package containerd

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/archive"
	"github.com/cruciblehq/crux/reference"
	"github.com/cruciblehq/crux/registry/cache"
)

func TestImportBundle(t *testing.T) {
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "image.tar"), []byte("image"), 0o644); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := archive.Write(&buf, src, "", archive.Zstd); err != nil {
		t.Fatal(err)
	}
	expected, err := reference.ComputeDigest(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	archives, err := cache.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer archives.Close()
	c := testAgent(t)
	c.cache = archives
	c.localResources = true

	digest, err := c.ImportBundle(context.Background(), &buf)
	if err != nil {
		t.Fatalf("ImportBundle() = %v", err)
	}
	if digest != expected.String() {
		t.Errorf("ImportBundle() = %q, want %q", digest, expected)
	}
	ok, err := archives.Has(expected.String())
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Errorf("cache has %q = false, want true", expected)
	}
}

func TestImportBundleRefusesLocalResources(t *testing.T) {
	c := testAgent(t)
	_, err := c.ImportBundle(context.Background(), bytes.NewReader(nil))
	if !errors.Is(err, agent.ErrUnsupportedLocalResource) {
		t.Errorf("ImportBundle() = %v, want %v", err, agent.ErrUnsupportedLocalResource)
	}
}

func TestImportBundleClosed(t *testing.T) {
	c := testAgent(t)
	c.closed.Store(true)
	_, err := c.ImportBundle(context.Background(), bytes.NewReader(nil))
	if !errors.Is(err, agent.ErrClosed) {
		t.Errorf("ImportBundle() = %v, want %v", err, agent.ErrClosed)
	}
}
