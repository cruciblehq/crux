package registry

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cruciblehq/crux/reference"
	"github.com/cruciblehq/crux/xhttp"
)

func TestResolveRelease_ReadsEveryPage(t *testing.T) {
	res := validResource()
	res.Namespace = "acme"
	res.Name = "api"
	res.Type = "service"
	release := func(version string) Release {
		rel := validRelease()
		rel.Namespace = "acme"
		rel.Resource = "api"
		rel.Version = version
		return rel
	}
	mux := http.NewServeMux()
	mux.HandleFunc(fmt.Sprintf("GET %s", PatternResource), func(w http.ResponseWriter, _ *http.Request) {
		_ = xhttp.Write(w, MediaTypeResource, BodyFormat, http.StatusOK, res)
	})
	mux.HandleFunc(fmt.Sprintf("GET %s", PatternReleaseList), func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get(ParamCursor) == "" {
			_ = xhttp.Write(w, MediaTypeReleaseList, BodyFormat, http.StatusOK, ReleaseList{
				Releases:   []Release{release("1.0.0")},
				NextCursor: "second",
			})
			return
		}
		_ = xhttp.Write(w, MediaTypeReleaseList, BodyFormat, http.StatusOK, ReleaseList{
			Releases: []Release{release("1.2.0")},
		})
	})
	mux.HandleFunc(fmt.Sprintf("GET %s", PatternRelease), func(w http.ResponseWriter, r *http.Request) {
		_ = xhttp.Write(w, MediaTypeRelease, BodyFormat, http.StatusOK, release(r.PathValue(ParamVersion)))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	client := testClient(t, reference.MustParseRegistry(srv.URL), nil)
	ref, err := reference.Parse("acme/api ^1.0.0", "service")
	if err != nil {
		t.Fatal(err)
	}

	rel, err := ResolveRelease(context.Background(), client, ref.WithDefaults(client.registry, ""))
	if err != nil {
		t.Fatal(err)
	}
	if rel.Version != "1.2.0" {
		t.Errorf("Version = %q, want %q", rel.Version, "1.2.0")
	}
}

func TestResolveRelease_MissingResource(t *testing.T) {
	client := errorServer(t, Error{
		Code:    ErrorCodeNotFound,
		Message: "resource not found",
	})
	ref, err := reference.Parse("acme/api 1.0.0", "service")
	if err != nil {
		t.Fatal(err)
	}

	_, err = ResolveRelease(context.Background(), client, ref.WithDefaults(client.registry, ""))

	if !errors.Is(err, ErrReleaseNotFound) {
		t.Fatalf("ResolveRelease() = %v, want %v", err, ErrReleaseNotFound)
	}
	if !strings.Contains(err.Error(), "acme/api") {
		t.Errorf("ResolveRelease() = %v, want an error naming the resource", err)
	}
}
