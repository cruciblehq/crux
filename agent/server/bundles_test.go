package server

import (
	"net/http"
	"testing"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/xhttp"
)

func TestImportBundle(t *testing.T) {
	a := &fakeAgent{}

	w := serve(newServer(t, a), http.MethodPost, agent.BundleListPath(), agent.MediaTypeBundle.String(), []byte("bundle"))
	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusCreated)
	}
	if loc := w.Header().Get(xhttp.HeaderLocation); loc != agent.BundlePath(fakeBundleDigest) {
		t.Errorf("Location = %q, want %q", loc, agent.BundlePath(fakeBundleDigest))
	}
	if a.body != "bundle" {
		t.Errorf("body = %q, want %q", a.body, "bundle")
	}
}

func TestImportBundleUnsupportedLocalResource(t *testing.T) {
	w := serve(newServer(t, &fakeAgent{err: agent.ErrUnsupportedLocalResource}), http.MethodPost, agent.BundleListPath(), agent.MediaTypeBundle.String(), []byte("bundle"))
	checkError(t, w, agent.ErrorCodeUnsupportedLocalResource)
}

func TestImportBundleWrongMediaType(t *testing.T) {
	w := serve(newServer(t, &fakeAgent{}), http.MethodPost, agent.BundleListPath(), agent.MediaTypeImageArchive.String(), []byte("bundle"))
	checkError(t, w, agent.ErrorCodeBadRequest)
}
