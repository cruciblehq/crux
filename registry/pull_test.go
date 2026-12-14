package registry

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/cruciblehq/crux/spec/reference"
	"github.com/cruciblehq/crux/spec/registry/cache"
	"github.com/cruciblehq/crux/utils/httpx"
)

// Serves acme/api with one release, at version 1.0.0, that holds the build with digest.
func releaseServer(t *testing.T, digest string) *Client {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc(fmt.Sprintf("GET %s", PatternResource), func(w http.ResponseWriter, _ *http.Request) {
		_ = httpx.Write(w, MediaTypeResource, BodyFormat, http.StatusOK, Resource{
			Namespace: "acme",
			Name:      "api",
			Type:      "service",
		})
	})
	mux.HandleFunc(fmt.Sprintf("GET %s", PatternReleaseList), func(w http.ResponseWriter, _ *http.Request) {
		_ = httpx.Write(w, MediaTypeReleaseList, BodyFormat, http.StatusOK, ReleaseList{
			Releases: []Release{
				{Version: "1.0.0"},
			},
		})
	})
	mux.HandleFunc(fmt.Sprintf("GET %s", PatternRelease), func(w http.ResponseWriter, _ *http.Request) {
		_ = httpx.Write(w, MediaTypeRelease, BodyFormat, http.StatusOK, Release{
			Namespace: "acme",
			Resource:  "api",
			Version:   "1.0.0",
			Size:      1,
			Digest:    digest,
		})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	client, err := NewClient(reference.MustParseRegistry(srv.URL), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func TestPull_FrozenToAnotherBuild(t *testing.T) {
	client := releaseServer(t, "sha256:aaaa")
	c, err := cache.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	ref, err := reference.Parse("acme/api 1.0.0 sha256:bbbb", "service")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Pull(context.Background(), client, c, ref.WithDefaults(client.registry, "")); !errors.Is(err, cache.ErrInvalidArchive) {
		t.Errorf("Pull() = %v, want %v", err, cache.ErrInvalidArchive)
	}
}
