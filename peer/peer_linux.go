package peer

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

	"github.com/cruciblehq/crux/utils/crex"
)

// Description of errors from [Cgroup].
const descCgroup = "cannot read the cgroup of the peer"

// Returns the cgroup v2 path of the process that opened conn, a Unix socket
// connection, such as "/system.slice/app/worker".
//
// The kernel gives the process as a pidfd where it supports SO_PEERPIDFD
// (Linux 6.5 and later), and the cgroup is read only while the pidfd shows
// the process is alive, so a process ID reused by another process cannot
// mislead it. Older kernels give only the process ID (SO_PEERCRED). Fails
// with [ErrPeerNotFound] when the process has exited.
func Cgroup(conn syscall.Conn) (string, error) {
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
		if err := unix.PidfdSendSignal(pidfd, 0, nil, 0); err != nil {
			return "", crex.Fail(ErrPeerNotFound).
				Description(descCgroup).
				Reason("the peer exited while its cgroup was read").
				Err()
		}
	}
	return cgroup, nil
}

// Returns a pidfd of the process that opened conn, or -1 and its process ID
// when the kernel has no SO_PEERPIDFD.
func peerProcess(conn syscall.Conn) (int, int, error) {
	raw, err := conn.SyscallConn()
	if err != nil {
		return -1, 0, crex.From(err).
			Description(descCgroup).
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
			Description(descCgroup).
			Reason("the kernel did not report the peer of the connection").
			Err()
	}
	return pidfd, pid, nil
}

// Returns the process ID pidfd refers to, from the fdinfo of pidfd.
//
// The kernel reports -1 for a process that exited.
func pidOf(pidfd int) (int, error) {
	data, err := os.ReadFile(fmt.Sprintf("/proc/self/fdinfo/%d", pidfd))
	if err != nil {
		return 0, crex.From(crex.Explain(err)).
			Description(descCgroup).
			Err()
	}
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		value, ok := strings.CutPrefix(scanner.Text(), "Pid:")
		if !ok {
			continue
		}
		pid, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil || pid <= 0 {
			return 0, crex.Fail(ErrPeerNotFound).
				Description(descCgroup).
				Reason("the peer has exited").
				Err()
		}
		return pid, nil
	}
	return 0, crex.Fail(nil).
		Description(descCgroup).
		Reason("the kernel did not report the process of a pidfd").
		Err()
}

// Returns the cgroup v2 path of process pid, from /proc/pid/cgroup.
func readCgroup(pid int) (string, error) {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/cgroup", pid))
	if errors.Is(err, os.ErrNotExist) {
		return "", crex.Fail(ErrPeerNotFound).
			Description(descCgroup).
			Reason("the peer has exited").
			Err()
	}
	if err != nil {
		return "", crex.From(crex.Explain(err)).
			Description(descCgroup).
			Err()
	}
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		if path, ok := strings.CutPrefix(scanner.Text(), "0::"); ok {
			return path, nil
		}
	}
	return "", crex.Fail(nil).
		Description(descCgroup).
		Reason("the peer is in no cgroup v2").
		Err()
}
