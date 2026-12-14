package registry

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/cruciblehq/crux/spec/reference"
	"github.com/cruciblehq/crux/spec/registry/cache"
)

func TestRemoveRelease(t *testing.T) {
	var removed string
	mux := http.NewServeMux()
	mux.HandleFunc(fmt.Sprintf("DELETE %s", PatternRelease), func(w http.ResponseWriter, r *http.Request) {
		removed = r.URL.Path
		w.WriteHeader(http.StatusNoContent)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	reg := reference.MustParseRegistry(srv.URL)
	cacheDir := t.TempDir()
	src, err := NewSource(reg, "acme", cacheDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := src.Parse("service", "acme/api 1.2.0")
	if err != nil {
		t.Fatal(err)
	}
	c, err := cache.Open(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Put(ref.String(), bytes.NewReader([]byte("archive"))); err != nil {
		t.Fatal(err)
	}
	c.Close()

	if err := src.RemoveRelease(context.Background(), ref); err != nil {
		t.Fatalf("RemoveRelease() = %v, want nil", err)
	}

	if removed != ReleasePath("acme", "api", "1.2.0") {
		t.Errorf("removed path = %q, want %q", removed, ReleasePath("acme", "api", "1.2.0"))
	}
	c, err = cache.Open(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if entries, _ := Cached(c, ref); len(entries) != 0 {
		t.Errorf("cache entries = %d after RemoveRelease, want 0", len(entries))
	}
}

func TestRemoveReleaseRange(t *testing.T) {
	src, err := NewSource(reference.MustParseRegistry("http://127.0.0.1:1"), "acme", t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := src.Parse("service", "acme/api ^1.2.0")
	if err != nil {
		t.Fatal(err)
	}

	if err := src.RemoveRelease(context.Background(), ref); !errors.Is(err, ErrInvalidRelease) {
		t.Errorf("RemoveRelease() = %v, want %v", err, ErrInvalidRelease)
	}
}
