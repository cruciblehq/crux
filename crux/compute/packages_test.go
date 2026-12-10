package compute

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/cruciblehq/crux/spec/agent"
	"github.com/cruciblehq/crux/utils/httpx"
)

func servePackageLocation(t *testing.T, location string) *client {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodPost, agent.PatternPackageList), func(w http.ResponseWriter, r *http.Request) {
		if data := readData(t, r, agent.MediaTypePackageArchive); data != "package" {
			t.Errorf("body = %q, want %q", data, "package")
		}
		w.Header().Set(httpx.HeaderLocation, location)
		w.WriteHeader(http.StatusCreated)
	})
	return serveClient(t, mux)
}

func TestImportPackage(t *testing.T) {
	c := servePackageLocation(t, agent.PackagePath("sha256:abc"))

	digest, err := c.ImportPackage(context.Background(), strings.NewReader("package"))
	if err != nil {
		t.Fatalf("ImportPackage() = %v, want nil", err)
	}
	if digest != "sha256:abc" {
		t.Errorf("ImportPackage() = %q, want %q", digest, "sha256:abc")
	}
}

func TestImportPackageLocationURL(t *testing.T) {
	c := servePackageLocation(t, "https://cruxd.example.com/packages/sha256%3Aabc")

	digest, err := c.ImportPackage(context.Background(), strings.NewReader("package"))
	if err != nil {
		t.Fatalf("ImportPackage() = %v, want nil", err)
	}
	if digest != "sha256:abc" {
		t.Errorf("ImportPackage() = %q, want %q", digest, "sha256:abc")
	}
}

func TestImportPackageWithoutLocation(t *testing.T) {
	c := servePackageLocation(t, "")

	if _, err := c.ImportPackage(context.Background(), strings.NewReader("package")); !errors.Is(err, ErrCruxd) {
		t.Errorf("ImportPackage() = %v, want %v", err, ErrCruxd)
	}
}

func TestImportPackageLocationNotPackage(t *testing.T) {
	c := servePackageLocation(t, agent.ImagePath("sha256:abc"))

	if _, err := c.ImportPackage(context.Background(), strings.NewReader("package")); !errors.Is(err, ErrCruxd) {
		t.Errorf("ImportPackage() = %v, want %v", err, ErrCruxd)
	}
}

func TestImportPackageLocalResource(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodPost, agent.PatternPackageList), func(w http.ResponseWriter, r *http.Request) {
		writeError(t, w, agent.ErrorCodeLocalResource, "local resources are not accepted")
	})
	c := serveClient(t, mux)

	if _, err := c.ImportPackage(context.Background(), strings.NewReader("package")); !errors.Is(err, agent.ErrUnsupportedLocalResource) {
		t.Errorf("ImportPackage() = %v, want %v", err, agent.ErrUnsupportedLocalResource)
	}
}
