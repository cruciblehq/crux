//go:build windows

package file

import (
	"errors"

	"github.com/cruciblehq/crux/utils/crex"
)

// Returns the fraction of the file system holding path that is in use.
//
// Not supported on Windows; always returns an error that wraps
// [errors.ErrUnsupported].
func DiskUsage(_ string) (float64, error) {
	return 0, crex.Developerf(errors.ErrUnsupported, "disk usage is not supported on Windows")
}
