package xhttp

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/cruciblehq/crux/codec"
	"github.com/cruciblehq/crux/xmime"
)

type payload struct {
	Name string `codec:"name"`
}

const testType = xmime.MediaType("application/vnd.test.payload.v1")

func TestDecodeRequest(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"a"}`))
	r.Header.Set(HeaderContentType, testType.With(codec.JSON))

	var p payload
	if err := DecodeRequest(r, testType, codec.JSON, &p); err != nil {
		t.Fatalf("DecodeRequest() = %v, want nil", err)
	}
	if p.Name != "a" {
		t.Errorf("Name = %q, want %q", p.Name, "a")
	}
}

func TestDecodeRequestWrongType(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"a"}`))
	r.Header.Set(HeaderContentType, "application/json")

	var p payload
	if err := DecodeRequest(r, testType, codec.JSON, &p); !errors.Is(err, ErrUnexpectedContentType) {
		t.Errorf("DecodeRequest() = %v, want %v", err, ErrUnexpectedContentType)
	}
}

func TestDecodeRequestInvalidBody(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{bad`))
	r.Header.Set(HeaderContentType, testType.With(codec.JSON))

	var p payload
	if err := DecodeRequest(r, testType, codec.JSON, &p); !errors.Is(err, ErrInvalidBody) {
		t.Errorf("DecodeRequest() = %v, want %v", err, ErrInvalidBody)
	}
}

func TestWrite(t *testing.T) {
	w := httptest.NewRecorder()

	if err := Write(w, testType, codec.JSON, http.StatusCreated, payload{Name: "a"}); err != nil {
		t.Fatalf("Write() = %v, want nil", err)
	}
	if w.Code != http.StatusCreated {
		t.Errorf("status = %d, want %d", w.Code, http.StatusCreated)
	}
	if ct := w.Header().Get(HeaderContentType); ct != testType.With(codec.JSON) {
		t.Errorf("Content-Type = %q, want %q", ct, testType.With(codec.JSON))
	}
	var p payload
	if err := codec.Decode(w.Body.Bytes(), &p, codec.JSON); err != nil || p.Name != "a" {
		t.Errorf("body = %q, want a payload named a", w.Body.String())
	}
}

func TestWriteUnencodable(t *testing.T) {
	w := httptest.NewRecorder()

	if err := Write(w, testType, codec.JSON, http.StatusOK, func() {}); err == nil {
		t.Fatal("Write() of a function = nil, want an error")
	}
	if w.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", w.Code, http.StatusInternalServerError)
	}
}

func testListener(t *testing.T) net.Listener {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	return ln
}

func TestServe(t *testing.T) {
	ln := testListener(t)
	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}),
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- Serve(ctx, srv, ln, time.Second)
	}()

	resp, err := http.Get(fmt.Sprintf("http://%s", ln.Addr()))
	if err != nil {
		t.Fatalf("Get() = %v, want nil", err)
	}
	resp.Body.Close()
	cancel()
	if err := <-done; err != nil {
		t.Errorf("Serve() = %v, want nil", err)
	}
}

func TestServeTLS(t *testing.T) {
	ts := httptest.NewTLSServer(http.NotFoundHandler())
	cert := ts.TLS.Certificates[0]
	client := ts.Client()
	ts.Close()

	ln := testListener(t)
	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}),
		TLSConfig: &tls.Config{
			Certificates: []tls.Certificate{cert},
		},
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- Serve(ctx, srv, ln, time.Second)
	}()

	resp, err := client.Get(fmt.Sprintf("https://%s", ln.Addr()))
	if err != nil {
		t.Fatalf("Get() = %v, want nil", err)
	}
	resp.Body.Close()
	cancel()
	if err := <-done; err != nil {
		t.Errorf("Serve() = %v, want nil", err)
	}
}

func TestServeClosedListener(t *testing.T) {
	ln := testListener(t)
	ln.Close()

	if err := Serve(context.Background(), &http.Server{}, ln, time.Second); err == nil {
		t.Error("Serve() on a closed listener = nil, want an error")
	}
}

func TestDecodeRequestYAML(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("name: a\n"))
	r.Header.Set(HeaderContentType, testType.With(codec.YAML))

	var p payload
	if err := DecodeRequest(r, testType, codec.YAML, &p); err != nil {
		t.Fatalf("DecodeRequest() = %v, want nil", err)
	}
	if p.Name != "a" {
		t.Errorf("Name = %q, want %q", p.Name, "a")
	}
}

func TestDecodeRequestFormatMismatch(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"a"}`))
	r.Header.Set(HeaderContentType, testType.With(codec.JSON))

	var p payload
	if err := DecodeRequest(r, testType, codec.YAML, &p); !errors.Is(err, ErrUnexpectedContentType) {
		t.Errorf("DecodeRequest() = %v, want %v", err, ErrUnexpectedContentType)
	}
}
