//go:build windows

package xos

import (
	"errors"
	"os"

	"github.com/cruciblehq/crux/crex"
)

// Error returned by every file locking function, since only the developers of
// this package can add locking on Windows.
var errUnsupportedLocking = crex.Developerf(errors.ErrUnsupported, "file locking is not supported on Windows")

// Acquires an exclusive file lock on f.
//
// File locking is not supported on Windows; always fails with
// [errors.ErrUnsupported].
func Lock(_ *os.File) error {
	return errUnsupportedLocking
}

// Releases the file lock on f.
//
// File locking is not supported on Windows; always fails with
// [errors.ErrUnsupported].
func Unlock(_ *os.File) error {
	return errUnsupportedLocking
}
