package xhttp

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"

	"github.com/cruciblehq/crux/crex"
)

// Key of a request's identifier in log records and in error details.
const RequestIDKey = "request_id"

// Number of random bytes in a request identifier.
const requestIDBytes = 8

// Key of the request identifier in a request context.
type requestIDContextKey struct{}

// Returns a handler that gives every request an identifier before calling h.
//
// The identifier is random so it reveals nothing about the server. Handlers
// read it with [RequestID] and the response carries it in the [HeaderRequestID]
// header, so a client can name the request to whoever runs the server. The
// request's context also carries it as a log attribute under [RequestIDKey]
// ([crex.WithLogAttrs]), so every record logged with that context names the
// request.
func WithRequestID(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := newRequestID()
		w.Header().Set(HeaderRequestID, id)
		ctx := context.WithValue(r.Context(), requestIDContextKey{}, id)
		h.ServeHTTP(w, r.WithContext(crex.WithLogAttrs(ctx, RequestIDKey, id)))
	})
}

// Returns the identifier [WithRequestID] gave ctx's request, or the empty
// string when it gave none.
func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDContextKey{}).(string)
	return id
}

// Returns a new random request identifier in hexadecimal.
func newRequestID() string {
	b := make([]byte, requestIDBytes)
	_, _ = rand.Read(b) // Never fails, as crypto/rand documents.
	return hex.EncodeToString(b)
}

// Returns a handler that calls h and turns a panic in it into an error.
//
// A panic is a defect of the program, so the error blames its developers, and
// fail answers the request with it, as it answers any other failure.
func Recover(h http.Handler, fail func(http.ResponseWriter, *http.Request, error)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		err := crex.Catch(func() error {
			h.ServeHTTP(w, r)
			return nil
		})
		if err != nil {
			fail(w, r, crex.From(err).Description("failed to handle the request").Err())
		}
	})
}
