package registry

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cruciblehq/spec/reference"
	"github.com/cruciblehq/utils-go/crex"
	"github.com/cruciblehq/utils-go/httpx"
)

func TestResolveRelease_ReadsEveryPage(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(fmt.Sprintf("GET %s", PatternResource), func(w http.ResponseWriter, _ *http.Request) {
		_ = httpx.Write(w, MediaTypeResource, BodyFormat, http.StatusOK, Resource{Namespace: "acme", Name: "api", Type: "service"})
	})
	mux.HandleFunc(fmt.Sprintf("GET %s", PatternReleaseList), func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get(ParamCursor) == "" {
			_ = httpx.Write(w, MediaTypeReleaseList, BodyFormat, http.StatusOK, ReleaseList{Releases: []Release{{Version: "1.0.0"}}, NextCursor: "second"})
			return
		}
		_ = httpx.Write(w, MediaTypeReleaseList, BodyFormat, http.StatusOK, ReleaseList{Releases: []Release{{Version: "1.2.0"}}})
	})
	mux.HandleFunc(fmt.Sprintf("GET %s", PatternRelease), func(w http.ResponseWriter, r *http.Request) {
		_ = httpx.Write(w, MediaTypeRelease, BodyFormat, http.StatusOK, Release{Namespace: "acme", Resource: "api", Version: r.PathValue(ParamVersion)})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	client, err := NewClient(reference.MustParseRegistry(srv.URL), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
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
	client := errorServer(t, Error{Code: ErrorCodeNotFound, Message: "resource not found"})
	ref, err := reference.Parse("acme/api 1.0.0", "service")
	if err != nil {
		t.Fatal(err)
	}

	_, err = ResolveRelease(context.Background(), client, ref.WithDefaults(client.registry, ""))

	if !errors.Is(err, ErrReleaseNotFound) {
		t.Fatalf("ResolveRelease() = %v, want ErrReleaseNotFound", err)
	}
	var cerr *crex.Error
	if !errors.As(err, &cerr) || cerr.Class() != crex.ErrorClassUser || !strings.Contains(cerr.Reason(), "acme/api") {
		t.Errorf("ResolveRelease() = %v, want a user error naming the resource", err)
	}
}
