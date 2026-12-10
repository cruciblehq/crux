//go:build windows

package file

import (
	"context"
	"errors"
	"os"

	"github.com/cruciblehq/crux/utils/crex"
)

// Error returned by every file locking function, since only the developers of
// this package can add locking on Windows.
var errUnsupportedLocking = crex.Developerf(errors.ErrUnsupported, "file locking is not supported on Windows")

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
