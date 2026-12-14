package registry

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cruciblehq/crux/spec/reference"
	"github.com/cruciblehq/crux/utils/httpx"
)

func createReleaseErrorServer(t *testing.T, code ErrorCode) *Client {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc(fmt.Sprintf("PUT %s", PatternRelease), func(w http.ResponseWriter, _ *http.Request) {
		_ = httpx.Write(w, MediaTypeError, BodyFormat, http.StatusConflict, Error{
			Code:    code,
			Message: "release refused",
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

func TestPush_InvalidVersion(t *testing.T) {
	src, err := NewSource(reference.MustParseRegistry("http://127.0.0.1:1"), "acme", t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	err = src.Push(context.Background(), "acme/api", "service", "1.0", strings.NewReader("archive"))
	if !errors.Is(err, ErrInvalidVersion) {
		t.Errorf("Push() = %v, want %v", err, ErrInvalidVersion)
	}
}

func TestCreateRelease_ReleaseExists(t *testing.T) {
	client := createReleaseErrorServer(t, ErrorCodeReleaseExists)
	ref, err := reference.Parse("acme/api 1.0.0", "service")
	if err != nil {
		t.Fatal(err)
	}
	err = createRelease(context.Background(), client, t.TempDir(), ref, "1.0.0", strings.NewReader("archive"))
	if !errors.Is(err, ErrReleaseExists) {
		t.Errorf("createRelease() = %v, want %v", err, ErrReleaseExists)
	}
}

func TestCreateRelease_Superseded(t *testing.T) {
	client := createReleaseErrorServer(t, ErrorCodeReleaseSuperseded)
	ref, err := reference.Parse("acme/api 1.0.0", "service")
	if err != nil {
		t.Fatal(err)
	}
	err = createRelease(context.Background(), client, t.TempDir(), ref, "1.0.0", strings.NewReader("archive"))
	if !errors.Is(err, ErrReleaseSuperseded) {
		t.Errorf("createRelease() = %v, want %v", err, ErrReleaseSuperseded)
	}
}
