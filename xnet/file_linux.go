//go:build linux

package xnet

import (
	"errors"
	"net"
	"os"

	"golang.org/x/sys/unix"

	"github.com/cruciblehq/crux/crex"
)

// Description of errors from [FileUnixConn].
const descFileUnixConn = "failed to take a Unix socket from a file"

// Returns the Unix socket of type typ on a copy of f's descriptor.
//
// The socket's domain and type are asked of the kernel, so a descriptor a
// process inherited is used only as the socket it is meant to be. The caller
// still closes f. Fails with [ErrInvalidSocket] when f is not a Unix socket
// of that type, and [ErrInvalidSocketType] when typ is not valid.
func FileUnixConn(f *os.File, typ SocketType) (*net.UnixConn, error) {
	if err := typ.Validate(); err != nil {
		return nil, err
	}
	if err := checkUnixSocket(f, typ); err != nil {
		return nil, err
	}
	c, err := net.FileConn(f)
	if err != nil {
		return nil, crex.From(crex.Explain(err)).
			Is(ErrInvalidSocket).
			Description(descFileUnixConn).
			Err()
	}
	conn, ok := c.(*net.UnixConn)
	if !ok {
		_ = c.Close()
		return nil, crex.Fail(ErrInvalidSocket).
			Description(descFileUnixConn).
			Reason("file descriptor %d is not a Unix socket", crex.Safe(f.Fd())).
			Err()
	}
	return conn, nil
}

// Checks that f is a Unix socket of type typ.
func checkUnixSocket(f *os.File, typ SocketType) error {
	raw, err := f.SyscallConn()
	if err != nil {
		return crex.From(err).
			Is(ErrInvalidSocket).
			Description(descFileUnixConn).
			Err()
	}
	var domain, kernelType int
	var optErr error
	err = raw.Control(func(fd uintptr) {
		domain, optErr = unix.GetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_DOMAIN)
		if optErr == nil {
			kernelType, optErr = unix.GetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_TYPE)
		}
	})
	if err = errors.Join(err, optErr); err != nil {
		return crex.From(crex.Explain(err)).
			Is(ErrInvalidSocket).
			Description(descFileUnixConn).
			Reason("file descriptor %d is not a socket", crex.Safe(f.Fd())).
			Err()
	}
	if domain != unix.AF_UNIX || kernelType != typ.unixType() {
		return crex.Fail(ErrInvalidSocket).
			Description(descFileUnixConn).
			Reason("file descriptor %d is not a Unix %s socket", crex.Safe(f.Fd()), crex.Safe(typ)).
			Err()
	}
	return nil
}
