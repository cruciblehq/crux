package client

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/xhttp"
)

func serveBundleLocation(t *testing.T, location string) *Client {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodPost, agent.PatternBundleList), func(w http.ResponseWriter, r *http.Request) {
		if data := readData(t, r, agent.MediaTypeBundle); data != "bundle" {
			t.Errorf("body = %q, want %q", data, "bundle")
		}
		w.Header().Set(xhttp.HeaderLocation, location)
		w.WriteHeader(http.StatusCreated)
	})
	return serveClient(t, mux)
}

func TestImportBundle(t *testing.T) {
	c := serveBundleLocation(t, agent.BundlePath("sha256:abc"))

	digest, err := c.ImportBundle(context.Background(), strings.NewReader("bundle"))
	if err != nil {
		t.Fatalf("ImportBundle() = %v, want nil", err)
	}
	if digest != "sha256:abc" {
		t.Errorf("ImportBundle() = %q, want %q", digest, "sha256:abc")
	}
}

func TestImportBundleLocationURL(t *testing.T) {
	c := serveBundleLocation(t, "https://cruxd.example.com/bundles/sha256%3Aabc")

	digest, err := c.ImportBundle(context.Background(), strings.NewReader("bundle"))
	if err != nil {
		t.Fatalf("ImportBundle() = %v, want nil", err)
	}
	if digest != "sha256:abc" {
		t.Errorf("ImportBundle() = %q, want %q", digest, "sha256:abc")
	}
}

func TestImportBundleWithoutLocation(t *testing.T) {
	c := serveBundleLocation(t, "")

	if _, err := c.ImportBundle(context.Background(), strings.NewReader("bundle")); !errors.Is(err, ErrCruxd) {
		t.Errorf("ImportBundle() = %v, want %v", err, ErrCruxd)
	}
}

func TestImportBundleLocationNotBundle(t *testing.T) {
	c := serveBundleLocation(t, agent.ImagePath("sha256:abc"))

	if _, err := c.ImportBundle(context.Background(), strings.NewReader("bundle")); !errors.Is(err, ErrCruxd) {
		t.Errorf("ImportBundle() = %v, want %v", err, ErrCruxd)
	}
}

func TestImportBundleLocalResource(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodPost, agent.PatternBundleList), func(w http.ResponseWriter, r *http.Request) {
		writeError(t, w, agent.ErrorCodeUnsupportedLocalResource, "local resources are not accepted")
	})
	c := serveClient(t, mux)

	if _, err := c.ImportBundle(context.Background(), strings.NewReader("bundle")); !errors.Is(err, agent.ErrUnsupportedLocalResource) {
		t.Errorf("ImportBundle() = %v, want %v", err, agent.ErrUnsupportedLocalResource)
	}
}
