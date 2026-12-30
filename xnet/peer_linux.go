//go:build linux

package xnet

import (
	"errors"
	"syscall"

	"golang.org/x/sys/unix"

	"github.com/cruciblehq/crux/crex"
)

// Description of errors from finding a socket's peer.
const descPeer = "failed to find the process at the other end of a Unix socket"

// Returns a pidfd of the process at the other end of conn, a Unix socket
// connection. The caller closes it.
//
// The process is the one that opened the connection. A pidfd keeps naming that
// process after it exits, so a process ID that another process reuses cannot
// mislead the caller. The kernel gives one from Linux 6.5 (SO_PEERPIDFD).
// Fails with [ErrUnsupportedPlatform] on older kernels, where [PeerPid] gives
// the process ID instead.
func PeerPidfd(conn syscall.Conn) (int, error) {
	var pidfd int
	err := withSocket(conn, func(fd int) error {
		var err error
		pidfd, err = unix.GetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_PEERPIDFD)
		return err
	})
	if errors.Is(err, unix.ENOPROTOOPT) {
		return -1, crex.Fail(ErrUnsupportedPlatform).
			Description(descPeer).
			Reason("the kernel gives no pidfd of a socket's peer").
			Err()
	}
	if err != nil {
		return -1, err
	}
	return pidfd, nil
}

// Returns the process ID of the process at the other end of conn, a Unix
// socket connection.
//
// The process may have exited by the time the caller uses the ID, and another
// process may have taken it. [PeerPidfd] has no such race, where the kernel
// supports it.
func PeerPid(conn syscall.Conn) (int, error) {
	var pid int
	err := withSocket(conn, func(fd int) error {
		cred, err := unix.GetsockoptUcred(fd, unix.SOL_SOCKET, unix.SO_PEERCRED)
		if err == nil {
			pid = int(cred.Pid)
		}
		return err
	})
	if err != nil {
		return 0, err
	}
	return pid, nil
}

// Calls fn with conn's descriptor, and describes its failure.
//
// The kernel's own error stays in the chain, so callers can tell an option the
// kernel lacks from other failures.
func withSocket(conn syscall.Conn, fn func(fd int) error) error {
	raw, err := conn.SyscallConn()
	if err != nil {
		return crex.From(err).
			Description(descPeer).
			Err()
	}
	var fnErr error
	if err := raw.Control(func(fd uintptr) { fnErr = fn(int(fd)) }); err != nil {
		return crex.From(err).
			Description(descPeer).
			Err()
	}
	if fnErr != nil {
		return crex.From(crex.Explain(fnErr)).
			Description(descPeer).
			Reason("the kernel did not report the connection's peer").
			Err()
	}
	return nil
}
