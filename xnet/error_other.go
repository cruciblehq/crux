//go:build !linux

package xnet

import (
	"runtime"

	"github.com/cruciblehq/crux/crex"
)

// Returns the error of what this platform does not support.
func unsupported() error {
	return crex.Newf(ErrUnsupportedPlatform, "%s has none of the Unix socket features this package needs", crex.Safe(runtime.GOOS))
}
