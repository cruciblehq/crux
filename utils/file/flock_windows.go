//go:build windows

package file

import (
	"context"
	"errors"
	"os"

	"github.com/cruciblehq/utils-go/crex"
)

// System error returned by every file locking function.
var errUnsupportedLocking = crex.SystemError("file locking is unavailable", "file locking is not supported on Windows").
	Cause(errors.ErrUnsupported).
	Err()

// Acquires an exclusive file lock on f.
//
// File locking is not supported on Windows; always returns an error that wraps
// [errors.ErrUnsupported].
func LockWithContext(_ context.Context, _ *os.File) error {
	return errUnsupportedLocking
}

// Acquires an exclusive file lock on f.
//
// File locking is not supported on Windows; always returns an error that wraps
// [errors.ErrUnsupported].
func Lock(_ *os.File) error {
	return errUnsupportedLocking
}

// Releases the file lock on f.
//
// File locking is not supported on Windows; always returns an error that wraps
// [errors.ErrUnsupported].
func Unlock(_ *os.File) error {
	return errUnsupportedLocking
}
