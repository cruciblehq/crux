//go:build windows

package file

import (
	"errors"

	"github.com/cruciblehq/utils-go/crex"
)

// Returns the fraction of the file system holding path that is in use.
//
// Not supported on Windows; always returns an error that wraps
// [errors.ErrUnsupported].
func DiskUsage(_ string) (float64, error) {
	return 0, crex.SystemError("cannot read disk usage", "disk usage is not supported on Windows").
		Cause(errors.ErrUnsupported).
		Err()
}
