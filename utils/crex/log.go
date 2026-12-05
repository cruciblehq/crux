package crex

import (
	"errors"
	"log/slog"
)

// Logs err to logger at error level, with attrs as key and value pairs.
//
// The message of the record says what failed ([Description]), and the error is
// an attribute that the crex formatters render with its reason and recovery.
// An error that is not a crex error is logged the same way, with unknown
// blame. A nil err logs nothing.
func LogError(logger *slog.Logger, err error, attrs ...any) {
	if err == nil {
		return
	}
	e := outermost(err)
	headline := Description(e)
	if headline == "" {
		headline = unnamedFailure
	}
	logger.Error(headline, append(attrs, slog.Any("error", e))...)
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
