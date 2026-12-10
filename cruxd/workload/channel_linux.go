//go:build linux

package workload

import (
	"errors"
	"io"
	"net"
	"os"

	"golang.org/x/sys/unix"

	"github.com/cruciblehq/crux/utils/crex"
)

// Returns the two ends of a new channel.
//
// Neither end passes to a program the process starts, unless it is passed
// explicitly ([channel.file]).
func channelPair() (*channel, *channel, error) {
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_SEQPACKET|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return nil, nil, crex.From(crex.Explain(err)).
			Description(descChannel).
			Err()
	}
	a, err := fdChannel(fds[0])
	if err != nil {
		_ = unix.Close(fds[1])
		return nil, nil, err
	}
	b, err := fdChannel(fds[1])
	if err != nil {
		_ = a.Close()
		return nil, nil, err
	}
	return a, b, nil
}

// Returns the end of a channel on f, which the agent passed to the companion.
//
// The end holds a copy of the file descriptor, so the caller still closes f.
// Fails with [ErrInvalidChannel] when f is not a Unix socket that keeps
// message boundaries.
func inheritChannel(f *os.File) (*channel, error) {
	if err := checkChannel(f); err != nil {
		return nil, err
	}
	return fileChannel(f)
}

// Receives the next message, whole.
//
// Waits for a message to arrive. Returns io.EOF once the other end is closed.
func (c *channel) receive() ([]byte, error) {
	size, err := c.nextSize()
	if err != nil {
		return nil, err
	}
	if size == 0 {
		return nil, io.EOF
	}
	msg := make([]byte, size)
	n, err := c.conn.Read(msg)
	if err != nil {
		return nil, crex.From(crex.Explain(err)).
			Description(descReceive).
			Err()
	}
	return msg[:n], nil
}

// Returns the size of the next message once one has arrived, without taking
// it from the socket, or zero when the other end is closed.
func (c *channel) nextSize() (int, error) {
	raw, err := c.conn.SyscallConn()
	if err != nil {
		return 0, crex.From(err).
			Description(descReceive).
			Err()
	}
	var size int
	var peekErr error
	err = raw.Read(func(fd uintptr) bool {
		size, peekErr = peekSize(int(fd))
		return !errors.Is(peekErr, unix.EAGAIN)
	})
	if err = errors.Join(err, peekErr); err != nil {
		return 0, crex.From(crex.Explain(err)).
			Description(descReceive).
			Err()
	}
	return size, nil
}

// Returns the size of the next message on the socket fd without taking it,
// trying again when a signal interrupts the call.
func peekSize(fd int) (int, error) {
	for {
		n, _, err := unix.Recvfrom(fd, nil, unix.MSG_PEEK|unix.MSG_TRUNC)
		if !errors.Is(err, unix.EINTR) {
			return n, err
		}
	}
}

// Returns the end of a channel on the file descriptor fd, which it takes over.
func fdChannel(fd int) (*channel, error) {
	f := os.NewFile(uintptr(fd), "channel")
	defer f.Close()
	return fileChannel(f)
}

// Returns the end of a channel on a copy of f, a Unix socket that keeps
// message boundaries.
func fileChannel(f *os.File) (*channel, error) {
	c, err := net.FileConn(f)
	if err != nil {
		return nil, crex.From(crex.Explain(err)).
			Description(descChannel).
			Err()
	}
	conn, ok := c.(*net.UnixConn)
	if !ok {
		_ = c.Close()
		return nil, crex.Fail(ErrInvalidChannel).
			Description(descChannel).
			Reason("the socket is not a Unix socket").
			Err()
	}
	return &channel{conn: conn}, nil
}

// Checks that f is a Unix socket that keeps message boundaries.
func checkChannel(f *os.File) error {
	raw, err := f.SyscallConn()
	if err != nil {
		return crex.From(err).
			Description(descChannel).
			Err()
	}
	var domain, typ int
	var optErr error
	err = raw.Control(func(fd uintptr) {
		domain, optErr = unix.GetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_DOMAIN)
		if optErr == nil {
			typ, optErr = unix.GetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_TYPE)
		}
	})
	if err = errors.Join(err, optErr); err != nil {
		return crex.From(crex.Explain(err)).
			Description(descChannel).
			Err()
	}
	if domain != unix.AF_UNIX || typ != unix.SOCK_SEQPACKET {
		return crex.Fail(ErrInvalidChannel).
			Description(descChannel).
			Reason("the socket is not a Unix socket that keeps message boundaries").
			Err()
	}
	return nil
}
