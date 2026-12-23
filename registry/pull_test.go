package registry

import (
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

// Serves acme/api with one release, at version 1.0.0, that holds the build with digest.
func releaseServer(t *testing.T, digest string) *Client {
	t.Helper()
	res := validResource()
	res.Namespace = "acme"
	res.Name = "api"
	res.Type = "service"
	rel := validRelease()
	rel.Namespace = "acme"
	rel.Resource = "api"
	rel.Digest = digest
	mux := http.NewServeMux()
	mux.HandleFunc(fmt.Sprintf("GET %s", PatternResource), func(w http.ResponseWriter, _ *http.Request) {
		_ = xhttp.Write(w, MediaTypeResource, BodyFormat, http.StatusOK, res)
	})
	mux.HandleFunc(fmt.Sprintf("GET %s", PatternReleaseList), func(w http.ResponseWriter, _ *http.Request) {
		_ = xhttp.Write(w, MediaTypeReleaseList, BodyFormat, http.StatusOK, ReleaseList{
			Releases: []Release{rel},
		})
	})
	mux.HandleFunc(fmt.Sprintf("GET %s", PatternRelease), func(w http.ResponseWriter, _ *http.Request) {
		_ = xhttp.Write(w, MediaTypeRelease, BodyFormat, http.StatusOK, rel)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return testClient(t, reference.MustParseRegistry(srv.URL), nil)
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
