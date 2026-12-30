//go:build !linux

package xnet

import (
	"net"
)

// Returns the two ends of a new pair of Unix sockets. Fails with
// [ErrUnsupportedPlatform].
func Pair(_ SocketType) (*net.UnixConn, *net.UnixConn, error) {
	return nil, nil, unsupported()
}
