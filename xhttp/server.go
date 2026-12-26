package xhttp

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/cruciblehq/crux/codec"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/xmime"
)

// Decodes r's body into v after checking its media type, then validates v when
// it is a [codec.Validatable].
//
// The Content-Type header must name expected with format f's suffix (see
// [xmime.MediaType.With]). Returns [ErrUnexpectedContentType] otherwise,
// without reading the body. Returns [ErrInvalidBody] when the body cannot be
// read or decoded as f, or is not valid.
func DecodeRequest(r *http.Request, expected xmime.MediaType, f codec.Format, v any) error {
	if err := CheckContentType(r.Header.Get(HeaderContentType), expected.With(f)); err != nil {
		return err
	}
	data, err := io.ReadAll(r.Body)
	if err != nil {
		return crex.Wrapf(ErrInvalidBody, err, "the request body could not be read")
	}
	if err := codec.Decode(data, v, f); err != nil {
		return crex.Wrap(ErrInvalidBody, err)
	}
	if body, ok := v.(codec.Validatable); ok {
		if err := body.Validate(); err != nil {
			return crex.Wrap(ErrInvalidBody, err)
		}
	}
	return nil
}

// Writes v as a response encoded in format f, with media type mt and status.
//
// The Content-Type header is mt with f's suffix. When v cannot be encoded, a
// 500 is written instead and the error returned. Returns the error when the
// body cannot be written.
func Write(w http.ResponseWriter, mt xmime.MediaType, f codec.Format, status int, v any) error {
	data, err := codec.Encode(v, f)
	if err != nil {
		http.Error(w, "could not encode response", http.StatusInternalServerError)
		return err
	}
	w.Header().Set(HeaderContentType, mt.With(f))
	w.WriteHeader(status)
	if _, err := w.Write(data); err != nil {
		return writeError(err, "the response body could not be written")
	}
	return nil
}

// Serves srv on ln until ctx ends, then shuts it down gracefully.
//
// The server uses TLS when srv.TLSConfig is set, with the certificates it
// provides. Requests still in progress get up to timeout to finish once ctx
// ends. Serve closes ln. Returns the error that stopped the server, or nil
// after a clean shutdown.
func Serve(ctx context.Context, srv *http.Server, ln net.Listener, timeout time.Duration) error {
	errs := make(chan error, 1)
	go func() {
		if srv.TLSConfig != nil {
			errs <- srv.ServeTLS(ln, "", "")
		} else {
			errs <- srv.Serve(ln)
		}
	}()

	select {
	case err := <-errs:
		return stopError(err)
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), timeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return crex.From(err).
			Reason("the requests in progress did not finish within %s", crex.Safe(timeout)).
			Err()
	}
	if err := <-errs; !errors.Is(err, http.ErrServerClosed) {
		return stopError(err)
	}
	return nil
}

// Returns err, the error that stopped a server from serving.
func stopError(err error) error {
	return crex.From(crex.Explain(err)).
		Reason("the server stopped accepting connections").
		Err()
}
