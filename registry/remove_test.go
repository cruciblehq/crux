package registry

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/cruciblehq/crux/reference"
	"github.com/cruciblehq/crux/registry/cache"
	"github.com/cruciblehq/crux/xhttp"
)

func removalServer(t *testing.T, resourceType string) (reference.Registry, *string) {
	t.Helper()
	res := validResource()
	res.Namespace = "acme"
	res.Name = "api"
	res.Type = resourceType
	var removed string
	mux := http.NewServeMux()
	mux.HandleFunc(fmt.Sprintf("GET %s", PatternResource), func(w http.ResponseWriter, _ *http.Request) {
		_ = xhttp.Write(w, MediaTypeResource, BodyFormat, http.StatusOK, res)
	})
	mux.HandleFunc(fmt.Sprintf("DELETE %s", PatternRelease), func(w http.ResponseWriter, r *http.Request) {
		removed = r.URL.Path
		w.WriteHeader(http.StatusNoContent)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return reference.MustParseRegistry(srv.URL), &removed
}

func TestRemoveRelease(t *testing.T) {
	reg, removed := removalServer(t, "service")
	cacheDir := t.TempDir()
	src := testSource(t, reg, cacheDir)
	ref, err := src.Parse("", "acme/api 1.2.0")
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

	if *removed != ReleasePath("acme", "api", "1.2.0") {
		t.Errorf("removed path = %q, want %q", *removed, ReleasePath("acme", "api", "1.2.0"))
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

func TestRemoveReleaseOtherType(t *testing.T) {
	reg, removed := removalServer(t, "machine")
	src := testSource(t, reg, t.TempDir())
	ref, err := src.Parse("", "service acme/api 1.2.0")
	if err != nil {
		t.Fatal(err)
	}

	if err := src.RemoveRelease(context.Background(), ref); !errors.Is(err, ErrReleaseNotFound) {
		t.Errorf("RemoveRelease() = %v, want %v", err, ErrReleaseNotFound)
	}
	if *removed != "" {
		t.Errorf("removed path = %q, want nothing removed", *removed)
	}
}

func TestRemoveReleaseRange(t *testing.T) {
	src := testSource(t, reference.MustParseRegistry("http://127.0.0.1:1"), t.TempDir())
	ref, err := src.Parse("service", "acme/api ^1.2.0")
	if err != nil {
		t.Fatal(err)
	}

	if err := src.RemoveRelease(context.Background(), ref); !errors.Is(err, ErrInvalidRelease) {
		t.Errorf("RemoveRelease() = %v, want %v", err, ErrInvalidRelease)
	}
}
