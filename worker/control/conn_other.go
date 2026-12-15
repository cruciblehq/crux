//go:build !linux

package control

import (
	"os"
	"runtime"

	"github.com/cruciblehq/crux/crex"
)

// Returns the two ends of a new control connection. Only Linux has Unix socket
// pairs that keep message boundaries, so this fails with [ErrUnsupportedPlatform].
func Pair() (*Conn, *Conn, error) {
	return nil, nil, unsupported()
}

// Returns the end of a control connection on f. Fails with [ErrUnsupportedPlatform].
func inheritConn(_ *os.File) (*Conn, error) {
	return nil, unsupported()
}

// Receives the next message. Fails with [ErrUnsupportedPlatform].
func (c *Conn) receive() ([]byte, error) {
	return nil, unsupported()
}

// Returns the error of what this platform does not support.
func unsupported() error {
	return crex.Newf(ErrUnsupportedPlatform, "%s has no Unix socket pairs that keep message boundaries", crex.Safe(runtime.GOOS))
}
