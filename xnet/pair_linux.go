//go:build linux

package xnet

import (
	"net"
	"os"

	"golang.org/x/sys/unix"

	"github.com/cruciblehq/crux/crex"
)

// Description of errors from [Pair].
const descPair = "failed to open a pair of Unix sockets"

// Returns the two ends of a new pair of connected Unix sockets of type typ.
//
// Neither end passes to a program the process starts, unless it is passed
// explicitly. Fails with [ErrInvalidSocketType] when typ is not valid.
func Pair(typ SocketType) (*net.UnixConn, *net.UnixConn, error) {
	if err := typ.Validate(); err != nil {
		return nil, nil, err
	}
	fds, err := unix.Socketpair(unix.AF_UNIX, typ.unixType()|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return nil, nil, crex.From(crex.Explain(err)).
			Description(descPair).
			Err()
	}
	a, err := fdUnixConn(fds[0])
	if err != nil {
		_ = unix.Close(fds[1])
		return nil, nil, err
	}
	b, err := fdUnixConn(fds[1])
	if err != nil {
		_ = a.Close()
		return nil, nil, err
	}
	return a, b, nil
}

// Returns the Unix socket on the descriptor fd, which it takes over.
func fdUnixConn(fd int) (*net.UnixConn, error) {
	f := os.NewFile(uintptr(fd), "socket")
	defer f.Close()
	c, err := net.FileConn(f)
	if err != nil {
		return nil, crex.From(crex.Explain(err)).
			Description(descPair).
			Err()
	}
	conn, ok := c.(*net.UnixConn)
	if !ok {
		_ = c.Close()
		return nil, crex.Fail(ErrInvalidSocket).
			Description(descPair).
			Reason("the socket pair is not a pair of Unix sockets").
			Blame(crex.BlameDeveloper).
			Err()
	}
	return conn, nil
}
