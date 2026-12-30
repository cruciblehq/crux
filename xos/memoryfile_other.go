//go:build !linux

package xos

import (
	"os"
	"runtime"

	"github.com/cruciblehq/crux/crex"
)

// Returns a sealed file in memory that holds p. Only Linux has such files, so
// this fails with [ErrUnsupportedPlatform].
func SealedMemoryFile(_ string, _ []byte) (*os.File, error) {
	return nil, crex.Newf(ErrUnsupportedPlatform, "%s has no sealed memory files", crex.Safe(runtime.GOOS))
}
