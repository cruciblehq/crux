//go:build !linux

package peer

import (
	"runtime"
	"syscall"

	"github.com/cruciblehq/crux/utils/crex"
)

// Returns the cgroup of the process that opened conn. Only Linux reports it,
// so this fails with [ErrUnsupportedPlatform].
func Cgroup(_ syscall.Conn) (string, error) {
	return "", crex.Newf(ErrUnsupportedPlatform, "%s does not report the cgroup of a peer", crex.Safe(runtime.GOOS))
}
