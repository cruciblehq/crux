//go:build !linux

package xnet

import (
	"net"
	"os"
)

// Returns the Unix socket on a copy of f's descriptor. Fails with [ErrUnsupportedPlatform].
func FileUnixConn(_ *os.File, _ SocketType) (*net.UnixConn, error) {
	return nil, unsupported()
}
