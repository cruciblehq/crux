package client

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest/bundle"
	"github.com/cruciblehq/crux/xhttp"
	"github.com/cruciblehq/crux/xmime"
)

func route(method, pattern string) string {
	return fmt.Sprintf("%s %s", method, pattern)
}

func writeBody(t *testing.T, w http.ResponseWriter, status int, mt xmime.MediaType, v any) {
	t.Helper()
	if err := xhttp.Write(w, mt, agent.BodyFormat, status, v); err != nil {
		t.Fatalf("write response: %v", err)
	}
}

func writeError(t *testing.T, w http.ResponseWriter, code agent.ErrorCode, message string) {
	t.Helper()
	writeBody(t, w, code.HTTPStatus(), agent.MediaTypeError, agent.Error{
		Code:    code,
		Message: message,
	})
}

func readBody(t *testing.T, r *http.Request, mt xmime.MediaType, v any) {
	t.Helper()
	if err := xhttp.DecodeRequest(r, mt, agent.BodyFormat, v); err != nil {
		t.Errorf("decode request: %v", err)
	}
}

func readData(t *testing.T, r *http.Request, mt xmime.MediaType) string {
	t.Helper()
	if err := xhttp.CheckContentType(r.Header.Get(xhttp.HeaderContentType), mt.String()); err != nil {
		t.Errorf("request content type: %v", err)
	}
	data, err := io.ReadAll(r.Body)
	if err != nil {
		t.Errorf("read request: %v", err)
	}
	return string(data)
}

func tlsConfig(srv *httptest.Server) *tls.Config {
	return srv.Client().Transport.(*http.Transport).TLSClientConfig
}

func serveClient(t *testing.T, mux *http.ServeMux) *Client {
	t.Helper()
	mux.HandleFunc(route(http.MethodPost, agent.PatternHandshake), func(w http.ResponseWriter, r *http.Request) {
		writeBody(t, w, http.StatusOK, agent.MediaTypeHandshakeResponse, agent.HandshakeResponse{Version: agent.Version})
	})
	srv := httptest.NewTLSServer(mux)
	t.Cleanup(srv.Close)
	a, err := Dial(context.Background(), srv.Listener.Addr().String(), tlsConfig(srv), nil)
	if err != nil {
		t.Fatalf("Dial() = %v, want nil", err)
	}
	return a.(*Client)
}

func serveError(t *testing.T, code agent.ErrorCode) *Client {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodDelete, agent.PatternContainer), func(w http.ResponseWriter, r *http.Request) {
		writeError(t, w, code, "failure")
	})
	return serveClient(t, mux)
}

func TestDial(t *testing.T) {
	c := serveClient(t, http.NewServeMux())
	if err := c.Close(); err != nil {
		t.Errorf("Close() = %v, want nil", err)
	}
}

func TestDialSendsRevocations(t *testing.T) {
	var got agent.HandshakeRequest
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodPost, agent.PatternHandshake), func(w http.ResponseWriter, r *http.Request) {
		readBody(t, r, agent.MediaTypeHandshakeRequest, &got)
		writeBody(t, w, http.StatusOK, agent.MediaTypeHandshakeResponse, agent.HandshakeResponse{Version: agent.Version})
	})
	srv := httptest.NewTLSServer(mux)
	defer srv.Close()

	if _, err := Dial(context.Background(), srv.Listener.Addr().String(), tlsConfig(srv), []byte("crl")); err != nil {
		t.Fatalf("Dial() = %v, want nil", err)
	}
	if string(got.Revocations) != "crl" {
		t.Errorf("Revocations = %q, want %q", got.Revocations, "crl")
	}
	if got.Version != agent.Version {
		t.Errorf("Version = %q, want %q", got.Version, agent.Version)
	}
}

func TestDialIncompatibleVersion(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeBody(t, w, http.StatusOK, agent.MediaTypeHandshakeResponse, agent.HandshakeResponse{Version: "999"})
	}))
	defer srv.Close()

	_, err := Dial(context.Background(), srv.Listener.Addr().String(), tlsConfig(srv), nil)
	if !errors.Is(err, ErrUnsupportedAgentVersion) {
		t.Errorf("Dial() = %v, want %v", err, ErrUnsupportedAgentVersion)
	}
}

func TestDialUnreachable(t *testing.T) {
	srv := httptest.NewTLSServer(http.NotFoundHandler())
	addr := srv.Listener.Addr().String()
	srv.Close()

	_, err := Dial(context.Background(), addr, tlsConfig(srv), nil)
	if !errors.Is(err, ErrCruxd) {
		t.Errorf("Dial() = %v, want %v", err, ErrCruxd)
	}
}

func TestCloseLaterCallsFail(t *testing.T) {
	c := serveClient(t, http.NewServeMux())
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if err := c.Health(context.Background()); !errors.Is(err, agent.ErrClosed) {
		t.Errorf("Health() = %v, want %v", err, agent.ErrClosed)
	}
	if _, err := c.CreateContainer(context.Background(), "l1", "sha256:1", agent.ProfileNone, agent.ExecOptions{}); !errors.Is(err, agent.ErrClosed) {
		t.Errorf("CreateContainer() = %v, want %v", err, agent.ErrClosed)
	}
}

func TestCloseTwice(t *testing.T) {
	c := serveClient(t, http.NewServeMux())
	_ = c.Close()
	if err := c.Close(); err != nil {
		t.Errorf("Close() = %v, want nil", err)
	}
}

func TestHealth(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodGet, agent.PatternHealth), func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	c := serveClient(t, mux)

	if err := c.Health(context.Background()); err != nil {
		t.Errorf("Health() = %v, want nil", err)
	}
}

func TestHealthUnavailable(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodGet, agent.PatternHealth), func(w http.ResponseWriter, r *http.Request) {
		writeError(t, w, agent.ErrorCodeUnavailable, "containerd is not serving")
	})
	c := serveClient(t, mux)

	err := c.Health(context.Background())
	var e *agent.Error
	if !errors.Is(err, ErrCruxd) || !errors.As(err, &e) || e.Code != agent.ErrorCodeUnavailable {
		t.Errorf("Health() = %v, want an unavailable agent error", err)
	}
	if got := crex.BlameOf(err); got != crex.BlameSystem {
		t.Errorf("BlameOf() = %q, want %q", got, crex.BlameSystem)
	}
	if !crex.IsTransient(err) {
		t.Error("IsTransient() = false, want true")
	}
	if got, want := crex.Reason(err), "a service cruxd depends on is unavailable"; got != want {
		t.Errorf("Reason() = %q, want %q", got, want)
	}
}

func TestRefusedRequestHasNoBlame(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodDelete, agent.PatternContainer), func(w http.ResponseWriter, r *http.Request) {
		writeError(t, w, agent.ErrorCodeContainerNotFound, "container c1 does not exist")
	})
	c := serveClient(t, mux)

	err := c.RemoveContainer(context.Background(), "c1")
	if !errors.Is(err, agent.ErrContainerNotFound) {
		t.Errorf("RemoveContainer() = %v, want it to match ErrContainerNotFound", err)
	}
	if got := crex.BlameOf(err); got != crex.BlameUnknown {
		t.Errorf("BlameOf() = %q, want %q, since only the caller knows where the request came from", got, crex.BlameUnknown)
	}
	if got, want := crex.Reason(err), "container c1 does not exist on the instance"; got != want {
		t.Errorf("Reason() = %q, want %q, not the message of cruxd", got, want)
	}
}

func TestBlueprintErrorNamesBlueprint(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodDelete, agent.PatternBlueprint), func(w http.ResponseWriter, r *http.Request) {
		writeError(t, w, agent.ErrorCodeBlueprintRunning, "failure")
	})
	c := serveClient(t, mux)

	err := c.RemoveBlueprint(context.Background(), bundle.BlueprintID{Name: "acme/shop", Version: "1.0.0"})
	if got, want := crex.Reason(err), "blueprint acme/shop 1.0.0 is already running"; got != want {
		t.Errorf("Reason() = %q, want %q", got, want)
	}
}

func TestErrorAboutSubjectNotInRequest(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodGet, agent.PatternBlueprintList), func(w http.ResponseWriter, r *http.Request) {
		writeError(t, w, agent.ErrorCodeBlueprintNotFound, "failure")
	})
	c := serveClient(t, mux)

	_, err := c.ListBlueprints(context.Background())
	if got := crex.Reason(err); got != reasonCruxdFailed {
		t.Errorf("Reason() = %q, want %q", got, reasonCruxdFailed)
	}
}

func TestErrorCodeSentinels(t *testing.T) {
	tests := []struct {
		code     agent.ErrorCode
		sentinel error
	}{
		{agent.ErrorCodeLeaseNotFound, agent.ErrLeaseNotFound},
		{agent.ErrorCodeImageNotFound, agent.ErrImageNotFound},
		{agent.ErrorCodePathNotFound, agent.ErrPathNotFound},
		{agent.ErrorCodeContainerNotFound, agent.ErrContainerNotFound},
		{agent.ErrorCodeContainerRunning, agent.ErrContainerRunning},
		{agent.ErrorCodeContainerNotRunning, agent.ErrContainerNotRunning},
		{agent.ErrorCodeBlueprintNotFound, agent.ErrBlueprintNotFound},
		{agent.ErrorCodeBlueprintExists, agent.ErrBlueprintExists},
		{agent.ErrorCodeBlueprintRunning, agent.ErrBlueprintRunning},
		{agent.ErrorCodeBlueprintNotRunning, agent.ErrBlueprintNotRunning},
		{agent.ErrorCodeUnsupportedLocalResource, agent.ErrUnsupportedLocalResource},
		{agent.ErrorCodeUnsupportedFile, agent.ErrUnsupportedFile},
		{agent.ErrorCodeInvalidDigest, agent.ErrInvalidDigest},
		{agent.ErrorCodeAgentNotEnrolled, agent.ErrNotEnrolled},
		{agent.ErrorCodeEndpointNotFound, agent.ErrEndpointNotFound},
		{agent.ErrorCodeUnavailable, agent.ErrUnavailable},
	}
	for _, tt := range tests {
		t.Run(string(tt.code), func(t *testing.T) {
			c := serveError(t, tt.code)

			err := c.RemoveContainer(context.Background(), "c1")
			if !errors.Is(err, tt.sentinel) {
				t.Errorf("RemoveContainer() = %v, want %v", err, tt.sentinel)
			}
			if !errors.Is(err, ErrCruxd) {
				t.Errorf("RemoveContainer() = %v, want %v", err, ErrCruxd)
			}
			var e *agent.Error
			if !errors.As(err, &e) || e.Code != tt.code {
				t.Errorf("RemoveContainer() = %v, want an agent error with code %q", err, tt.code)
			}
		})
	}
}

func TestErrorCodeWithoutSentinel(t *testing.T) {
	c := serveError(t, agent.ErrorCodeInternalError)

	err := c.RemoveContainer(context.Background(), "c1")
	var e *agent.Error
	if !errors.Is(err, ErrCruxd) || !errors.As(err, &e) || e.Code != agent.ErrorCodeInternalError {
		t.Errorf("RemoveContainer() = %v, want an internal_error agent error", err)
	}
}

func TestErrorAtStatusOK(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodDelete, agent.PatternContainer), func(w http.ResponseWriter, r *http.Request) {
		writeBody(t, w, http.StatusOK, agent.MediaTypeError, agent.Error{
			Code:    agent.ErrorCodeContainerNotFound,
			Message: "container not found",
		})
	})
	c := serveClient(t, mux)

	if err := c.RemoveContainer(context.Background(), "c1"); !errors.Is(err, agent.ErrContainerNotFound) {
		t.Errorf("RemoveContainer() = %v, want %v", err, agent.ErrContainerNotFound)
	}
}

func TestUnexpectedStatus(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodDelete, agent.PatternContainer), func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "disk full", http.StatusInternalServerError)
	})
	c := serveClient(t, mux)

	err := c.RemoveContainer(context.Background(), "c1")
	var e *agent.Error
	if !errors.Is(err, ErrCruxd) || errors.As(err, &e) {
		t.Errorf("RemoveContainer() = %v, want a transport error", err)
	}
}

func TestEndpointNotFound(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodDelete, agent.PatternContainer), func(w http.ResponseWriter, r *http.Request) {
		writeError(t, w, agent.ErrorCodeEndpointNotFound, "the agent does not serve DELETE /containers/c1")
	})
	c := serveClient(t, mux)

	err := c.RemoveContainer(context.Background(), "c1")
	if !errors.Is(err, agent.ErrEndpointNotFound) {
		t.Errorf("RemoveContainer() = %v, want %v", err, agent.ErrEndpointNotFound)
	}
	if got := crex.Reason(err); got != reasonVersionMismatch {
		t.Errorf("Reason() = %q, want %q", got, reasonVersionMismatch)
	}
	if got := crex.BlameOf(err); got != crex.BlameSystem {
		t.Errorf("BlameOf() = %q, want %q", got, crex.BlameSystem)
	}
}

func TestEndpointNotFoundWithoutError(t *testing.T) {
	c := serveClient(t, http.NewServeMux())

	err := c.RemoveContainer(context.Background(), "c1")
	if !errors.Is(err, agent.ErrEndpointNotFound) {
		t.Errorf("RemoveContainer() = %v, want %v", err, agent.ErrEndpointNotFound)
	}
	if got := crex.Reason(err); got != reasonVersionMismatch {
		t.Errorf("Reason() = %q, want %q", got, reasonVersionMismatch)
	}
}

func TestUnexpectedContentType(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodPost, agent.PatternLeaseContainerList), func(w http.ResponseWriter, r *http.Request) {
		writeBody(t, w, http.StatusCreated, agent.MediaTypeImage, agent.Image{ID: "sha256:1"})
	})
	c := serveClient(t, mux)

	if _, err := c.CreateContainer(context.Background(), "l1", "sha256:1", agent.ProfileNone, agent.ExecOptions{}); !errors.Is(err, ErrCruxd) {
		t.Errorf("CreateContainer() = %v, want %v", err, ErrCruxd)
	}
}
