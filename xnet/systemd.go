package xnet

import (
	"net"
	"os"
	"strconv"

	"github.com/cruciblehq/crux/crex"
)

// Description of errors from [SystemdListeners].
const descSystemd = "failed to take the sockets systemd passed"

// Environment variables through which systemd passes sockets to the process
// it starts for them (sd_listen_fds).
const (
	listenPidEnv     = "LISTEN_PID"     // Process ID the sockets are for.
	listenFDsEnv     = "LISTEN_FDS"     // Number of sockets passed.
	listenFDNamesEnv = "LISTEN_FDNAMES" // Names of the sockets, separated by colons.
)

// File descriptor of the first socket systemd passes.
const listenFDsStart = 3

// Returns the listening sockets that systemd passed this process, or none when
// it passed none.
//
// With socket activation, systemd opens a service's sockets before it starts
// the service, so connections made early wait in the kernel rather than being
// refused. The sockets are for this process only when LISTEN_PID names it, and
// LISTEN_FDS counts them from file descriptor 3. The variables are removed, so
// the programs this process starts do not take the sockets for theirs. Fails
// with [ErrInvalidSocket] when LISTEN_FDS is not a count, or a socket systemd
// passed is not a listening socket.
func SystemdListeners() ([]net.Listener, error) {
	pid, fds := os.Getenv(listenPidEnv), os.Getenv(listenFDsEnv)
	for _, name := range []string{listenPidEnv, listenFDsEnv, listenFDNamesEnv} {
		if err := os.Unsetenv(name); err != nil {
			return nil, crex.From(err).
				Description(descSystemd).
				Err()
		}
	}
	if pid != strconv.Itoa(os.Getpid()) {
		return nil, nil
	}
	count, err := strconv.Atoi(fds)
	if err != nil || count < 0 {
		return nil, crex.Fail(ErrInvalidSocket).
			Description(descSystemd).
			Reason("%s %q is not a number of sockets", listenFDsEnv, fds).
			Err()
	}
	return listenersFrom(count)
}

// Returns the listening sockets on the count descriptors from [listenFDsStart],
// which it takes over.
func listenersFrom(count int) ([]net.Listener, error) {
	listeners := make([]net.Listener, 0, count)
	for fd := listenFDsStart; fd < listenFDsStart+count; fd++ {
		f := os.NewFile(uintptr(fd), "systemd socket")
		ln, err := net.FileListener(f)
		_ = f.Close()
		if err != nil {
			for _, l := range listeners {
				_ = l.Close()
			}
			return nil, crex.From(crex.Explain(err)).
				Is(ErrInvalidSocket).
				Description(descSystemd).
				Reason("file descriptor %d is not a listening socket", crex.Safe(fd)).
				Err()
		}
		listeners = append(listeners, ln)
	}
	return listeners, nil
}
