package main

import (
	"fmt"
	"net"
	"os"
	"strconv"

	"github.com/cruciblehq/crux/crex"
)

// File descriptor of the first socket systemd passes to a service it starts
// for its sockets.
const listenFDsStart = 3

// Description of errors from [listen].
const descListen = "cannot listen for the agent protocol"

// Returns the listener cruxd serves the agent protocol on.
//
// When systemd passes cruxd a socket (socket activation), that socket is the
// listener. systemd opens it early in boot, so a connection made before cruxd
// is ready waits in the kernel rather than being refused. Otherwise cruxd
// listens on port.
func listen(port int) (net.Listener, error) {
	ln, err := inheritListener()
	if err != nil || ln != nil {
		return ln, err
	}
	ln, err = net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		return nil, crex.From(crex.Explain(err)).
			Description(descListen).
			Detail("port", port).
			Err()
	}
	return ln, nil
}

// Returns the socket systemd passed to cruxd, or nil when it passed none.
//
// Follows sd_listen_fds: the sockets are for this process only when
// LISTEN_PID names it, and LISTEN_FDS counts them from [listenFDsStart]. The
// variables are removed, so the programs cruxd starts do not take the socket
// for theirs. Fails with [errInvalidSocket] when systemd passes other than one
// socket, or one that is not a listening socket.
func inheritListener() (net.Listener, error) {
	pid, fds := os.Getenv("LISTEN_PID"), os.Getenv("LISTEN_FDS")
	for _, name := range []string{"LISTEN_PID", "LISTEN_FDS", "LISTEN_FDNAMES"} {
		if err := os.Unsetenv(name); err != nil {
			return nil, crex.From(err).
				Description(descListen).
				Err()
		}
	}
	if pid != strconv.Itoa(os.Getpid()) {
		return nil, nil
	}
	if fds != "1" {
		return nil, crex.Fail(errInvalidSocket).
			Description(descListen).
			Reason("systemd passes %q sockets where one is expected", fds).
			Recovery("Set one ListenStream in the socket unit of cruxd.").
			Blame(crex.BlameSystem).
			Err()
	}
	f := os.NewFile(listenFDsStart, "systemd socket")
	defer f.Close()
	ln, err := net.FileListener(f)
	if err != nil {
		return nil, crex.From(crex.Explain(err)).
			Is(errInvalidSocket).
			Description(descListen).
			Reason("the socket systemd passes is not a listening socket").
			Blame(crex.BlameSystem).
			Err()
	}
	return ln, nil
}
