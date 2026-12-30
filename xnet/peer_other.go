//go:build !linux

package xnet

import "syscall"

// Returns a pidfd of the process at the other end of a Unix socket connection.
// Fails with [ErrUnsupportedPlatform].
func PeerPidfd(_ syscall.Conn) (int, error) {
	return -1, unsupported()
}

// Returns the process ID of the process at the other end of a Unix socket
// connection. Fails with [ErrUnsupportedPlatform].
func PeerPid(_ syscall.Conn) (int, error) {
	return 0, unsupported()
}
