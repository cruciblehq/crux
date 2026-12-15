//go:build !linux

package cgroup

import (
	"runtime"
	"syscall"

	"github.com/cruciblehq/crux/crex"
)

// Returns the cgroup of the process that opened conn. Only Linux reports it,
// so this fails with [ErrUnsupportedPlatform].
func Peer(_ syscall.Conn) (string, error) {
	return "", crex.Newf(ErrUnsupportedPlatform, "%s does not report the cgroup of a peer", crex.Safe(runtime.GOOS))
}
