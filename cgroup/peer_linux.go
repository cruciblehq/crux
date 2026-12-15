package cgroup

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"

	"github.com/cruciblehq/crux/crex"
)

// Description of errors from [Peer].
const descPeer = "cannot read the cgroup of the peer"

// Files of the proc file system that [Peer] reads.
const (
	fdinfoFormat     = "/proc/self/fdinfo/%d" // Facts about a file descriptor of this process, by number.
	procCgroupFormat = "/proc/%d/cgroup"      // Cgroups of a process, by process ID.
)

// Starts of the lines that [Peer] reads.
const (
	fdinfoPidPrefix = "Pid:" // Line of a pidfd's fdinfo that gives its process ID.
	cgroupV2Prefix  = "0::"  // Line of a process's cgroup file that gives its cgroup v2 path.
)

// Returns the cgroup of the process that opened conn, a Unix socket
// connection, such as "/system.slice/app/worker".
//
// The kernel gives the process as a pidfd where it supports SO_PEERPIDFD
// (Linux 6.5 and later), and the cgroup is read only while the pidfd shows
// the process is alive, so a process ID reused by another process cannot
// mislead it. Older kernels give only the process ID (SO_PEERCRED). Fails
// with [ErrPeerNotFound] when the process has exited.
func Peer(conn syscall.Conn) (string, error) {
	pidfd, pid, err := peerProcess(conn)
	if err != nil {
		return "", err
	}
	if pidfd >= 0 {
		defer unix.Close(pidfd)
		if pid, err = pidOf(pidfd); err != nil {
			return "", err
		}
	}
	cgroup, err := readCgroup(pid)
	if err != nil {
		return "", err
	}
	if pidfd >= 0 {
		if err := checkAlive(pidfd); err != nil {
			return "", err
		}
	}
	return cgroup, nil
}

// Fails with [ErrPeerNotFound] when the process of pidfd has exited and been
// reaped, so its process ID may name another process.
//
// Signal 0 checks the process without sending anything. A process that this
// one may not signal still exists, since the kernel checks permission only
// for a process it found.
func checkAlive(pidfd int) error {
	err := unix.PidfdSendSignal(pidfd, 0, nil, 0)
	switch {
	case err == nil, errors.Is(err, unix.EPERM):
		return nil
	case errors.Is(err, unix.ESRCH):
		return crex.Fail(ErrPeerNotFound).
			Description(descPeer).
			Reason("the peer exited while its cgroup was read").
			Err()
	default:
		return crex.From(crex.Explain(err)).
			Description(descPeer).
			Reason("the kernel did not say whether the peer is alive").
			Err()
	}
}

// Returns a pidfd of the process that opened conn, or -1 and its process ID
// when the kernel has no SO_PEERPIDFD.
func peerProcess(conn syscall.Conn) (int, int, error) {
	raw, err := conn.SyscallConn()
	if err != nil {
		return -1, 0, crex.From(err).
			Description(descPeer).
			Err()
	}
	pidfd, pid := -1, 0
	var sockErr error
	ctrlErr := raw.Control(func(fd uintptr) {
		pidfd, sockErr = unix.GetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_PEERPIDFD)
		if !errors.Is(sockErr, unix.ENOPROTOOPT) {
			return
		}
		var cred *unix.Ucred
		cred, sockErr = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
		if sockErr == nil {
			pidfd, pid = -1, int(cred.Pid)
		}
	})
	if err := errors.Join(ctrlErr, sockErr); err != nil {
		return -1, 0, crex.From(crex.Explain(err)).
			Description(descPeer).
			Reason("the kernel did not report the peer of the connection").
			Err()
	}
	return pidfd, pid, nil
}

// Returns the process ID pidfd refers to, from the fdinfo of pidfd.
//
// The kernel reports -1 for a process that exited.
func pidOf(pidfd int) (int, error) {
	data, err := os.ReadFile(fmt.Sprintf(fdinfoFormat, pidfd))
	if err != nil {
		return 0, crex.From(crex.Explain(err)).
			Description(descPeer).
			Err()
	}
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		value, ok := strings.CutPrefix(scanner.Text(), fdinfoPidPrefix)
		if !ok {
			continue
		}
		pid, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil || pid <= 0 {
			return 0, crex.Fail(ErrPeerNotFound).
				Description(descPeer).
				Reason("the peer has exited").
				Err()
		}
		return pid, nil
	}
	return 0, crex.Fail(nil).
		Description(descPeer).
		Reason("the kernel did not report the process of a pidfd").
		Err()
}

// Returns the cgroup v2 path of process pid, from /proc/pid/cgroup.
func readCgroup(pid int) (string, error) {
	data, err := os.ReadFile(fmt.Sprintf(procCgroupFormat, pid))
	if errors.Is(err, os.ErrNotExist) {
		return "", crex.Fail(ErrPeerNotFound).
			Description(descPeer).
			Reason("the peer has exited").
			Err()
	}
	if err != nil {
		return "", crex.From(crex.Explain(err)).
			Description(descPeer).
			Err()
	}
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		if path, ok := strings.CutPrefix(scanner.Text(), cgroupV2Prefix); ok {
			return path, nil
		}
	}
	return "", crex.Fail(nil).
		Description(descPeer).
		Reason("the peer is in no cgroup v2").
		Err()
}
