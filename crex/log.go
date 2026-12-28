package crex

import (
	"context"
	"errors"
	"log/slog"
	"slices"
)

// Key of the log attributes a context carries.
type logAttrsKey struct{}

// Returns a context whose log records carry attrs, given as key and value
// pairs, after the attributes ctx carries already.
//
// Code that logs with the context, through [slog.InfoContext] and the like,
// then does not repeat what its records are about. The handler of [NewHandler]
// adds the attributes to each record. A server, for example, adds a request's
// ID once, and every record logged while it handles the request names the request.
func WithLogAttrs(ctx context.Context, attrs ...any) context.Context {
	var r slog.Record
	r.Add(attrs...)
	carried := slices.Clip(logAttrs(ctx))
	r.Attrs(func(a slog.Attr) bool {
		carried = append(carried, a)
		return true
	})
	return context.WithValue(ctx, logAttrsKey{}, carried)
}

// Returns the log attributes ctx carries ([WithLogAttrs]).
func logAttrs(ctx context.Context) []slog.Attr {
	attrs, _ := ctx.Value(logAttrsKey{}).([]slog.Attr)
	return attrs
}

// Logs err to the default logger at error level, with ctx's log attributes and
// attrs as key and value pairs.
//
// The record's message says what failed ([Description]), and the error is an
// attribute that the crex formatters render with its reason and recovery. An
// error that is not a crex error is logged the same way, with unknown blame.
// A nil err logs nothing.
func LogError(ctx context.Context, err error, attrs ...any) {
	if err == nil {
		return
	}
	e := outermost(err)
	headline := Description(e)
	if headline == "" {
		headline = unnamedFailure
	}
	slog.ErrorContext(ctx, headline, append(attrs, slog.Any("error", e))...)
}

// Returns the outermost crex error of err, or a new one that wraps err when
// err holds none.
func outermost(err error) *Error {
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return &Error{cause: err}
}
