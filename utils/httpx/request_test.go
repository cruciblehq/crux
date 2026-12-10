package httpx

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/cruciblehq/crux/utils/crex"
)

func TestWithRequestID(t *testing.T) {
	var seen string
	h := WithRequestID(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		seen = RequestID(r.Context())
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if len(seen) != 2*requestIDBytes {
		t.Errorf("request ID = %q, want %d hexadecimal digits", seen, 2*requestIDBytes)
	}
	if got := rec.Header().Get(HeaderRequestID); got != seen {
		t.Errorf("header %s = %q, want %q", HeaderRequestID, got, seen)
	}
}

func TestRequestIDWithoutOne(t *testing.T) {
	if got := RequestID(httptest.NewRequest(http.MethodGet, "/", nil).Context()); got != "" {
		t.Errorf("RequestID() = %q, want empty", got)
	}
}

func TestRecoverTurnsPanicIntoDefect(t *testing.T) {
	var failed error
	h := Recover(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom")
	}), func(_ http.ResponseWriter, _ *http.Request, err error) {
		failed = err
	})
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	if got := crex.BlameOf(failed); got != crex.BlameDeveloper {
		t.Errorf("BlameOf() = %q, want %q", got, crex.BlameDeveloper)
	}
	if got, want := crex.Reason(failed), "the handler panicked with boom"; got != want {
		t.Errorf("Reason() = %q, want %q", got, want)
	}
}
