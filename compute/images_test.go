package compute

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/cruciblehq/spec/agent"
	"github.com/cruciblehq/utils-go/httpx"
)

func TestImportImage(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodPost, agent.PatternImageList), func(w http.ResponseWriter, r *http.Request) {
		if data := readData(t, r, agent.MediaTypeImageArchive); data != "archive" {
			t.Errorf("body = %q, want %q", data, "archive")
		}
		w.Header().Set(httpx.HeaderLocation, agent.ImagePath("sha256:1"))
		writeBody(t, w, http.StatusCreated, agent.MediaTypeImage, agent.Image{ID: "sha256:1"})
	})
	c := serveClient(t, mux)

	id, err := c.ImportImage(context.Background(), strings.NewReader("archive"))
	if err != nil {
		t.Fatalf("ImportImage() = %v, want nil", err)
	}
	if id != "sha256:1" {
		t.Errorf("ImportImage() = %q, want %q", id, "sha256:1")
	}
}

func TestImportImageStatusOK(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodPost, agent.PatternImageList), func(w http.ResponseWriter, r *http.Request) {
		writeBody(t, w, http.StatusOK, agent.MediaTypeImage, agent.Image{ID: "sha256:1"})
	})
	c := serveClient(t, mux)

	if _, err := c.ImportImage(context.Background(), strings.NewReader("archive")); !errors.Is(err, ErrCruxd) {
		t.Errorf("ImportImage() = %v, want %v", err, ErrCruxd)
	}
}

func TestExportImage(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodGet, agent.PatternImageArchive), func(w http.ResponseWriter, r *http.Request) {
		if id := r.PathValue(agent.ParamImage); id != "sha256:1" {
			t.Errorf("image = %q, want %q", id, "sha256:1")
		}
		w.Header().Set(httpx.HeaderContentType, agent.MediaTypeImageArchive.String())
		io.WriteString(w, "archive")
	})
	c := serveClient(t, mux)

	var buf bytes.Buffer
	if err := c.ExportImage(context.Background(), "sha256:1", &buf); err != nil {
		t.Fatalf("ExportImage() = %v, want nil", err)
	}
	if buf.String() != "archive" {
		t.Errorf("archive = %q, want %q", buf.String(), "archive")
	}
}

func TestExportImageNotFound(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodGet, agent.PatternImageArchive), func(w http.ResponseWriter, r *http.Request) {
		writeError(t, w, agent.ErrorCodeImageNotFound, "image not found")
	})
	c := serveClient(t, mux)

	if err := c.ExportImage(context.Background(), "sha256:1", io.Discard); !errors.Is(err, agent.ErrImageNotFound) {
		t.Errorf("ExportImage() = %v, want %v", err, agent.ErrImageNotFound)
	}
}

func TestExportImageFiles(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodGet, agent.PatternImageFiles), func(w http.ResponseWriter, r *http.Request) {
		if id := r.PathValue(agent.ParamImage); id != "sha256:1" {
			t.Errorf("image = %q, want %q", id, "sha256:1")
		}
		if p := r.URL.Query().Get(agent.QueryPath); p != "/app" {
			t.Errorf("path = %q, want %q", p, "/app")
		}
		w.Header().Set(httpx.HeaderContentType, agent.MediaTypeFileTree.String())
		io.WriteString(w, "tar")
	})
	c := serveClient(t, mux)

	rc, err := c.ExportImageFiles(context.Background(), "sha256:1", "/app")
	if err != nil {
		t.Fatalf("ExportImageFiles() = %v, want nil", err)
	}
	defer rc.Close()
	data, _ := io.ReadAll(rc)
	if string(data) != "tar" {
		t.Errorf("files = %q, want %q", data, "tar")
	}
}

func TestExportImageFilesPathNotFound(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodGet, agent.PatternImageFiles), func(w http.ResponseWriter, r *http.Request) {
		writeError(t, w, agent.ErrorCodePathNotFound, "path not found")
	})
	c := serveClient(t, mux)

	if _, err := c.ExportImageFiles(context.Background(), "sha256:1", "/missing"); !errors.Is(err, agent.ErrPathNotFound) {
		t.Errorf("ExportImageFiles() = %v, want %v", err, agent.ErrPathNotFound)
	}
}

func TestReadImageConfig(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodGet, agent.PatternImageConfig), func(w http.ResponseWriter, r *http.Request) {
		writeBody(t, w, http.StatusOK, agent.MediaTypeImageConfig, agent.ImageConfig{User: "image"})
	})
	c := serveClient(t, mux)

	cfg, err := c.ReadImageConfig(context.Background(), "sha256:1")
	if err != nil {
		t.Fatalf("ReadImageConfig() = %v, want nil", err)
	}
	if cfg.User != "image" {
		t.Errorf("User = %q, want %q", cfg.User, "image")
	}
}

func TestRemoveImage(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodDelete, agent.PatternImage), func(w http.ResponseWriter, r *http.Request) {
		if id := r.PathValue(agent.ParamImage); id != "sha256:1" {
			t.Errorf("image = %q, want %q", id, "sha256:1")
		}
		w.WriteHeader(http.StatusNoContent)
	})
	c := serveClient(t, mux)

	if err := c.RemoveImage(context.Background(), "sha256:1"); err != nil {
		t.Errorf("RemoveImage() = %v, want nil", err)
	}
}
