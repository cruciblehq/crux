package main

import (
	"fmt"
	"net"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/xnet"
)

// Description of errors from [listen].
const descListen = "failed to listen for the agent protocol"

// Go's name for TCP over IPv4 and IPv6 ([net.Listen]).
const networkTCP = "tcp"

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
	ln, err = net.Listen(networkTCP, fmt.Sprintf(":%d", port))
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
// Fails with [errInvalidSocket] when systemd passes more than one socket, or
// one that is not a listening socket.
func inheritListener() (net.Listener, error) {
	listeners, err := xnet.SystemdListeners()
	if err != nil {
		return nil, crex.From(crex.Wrap(errInvalidSocket, err)).
			Description(descListen).
			Blame(crex.BlameSystem).
			Err()
	}
	switch len(listeners) {
	case 0:
		return nil, nil
	case 1:
		return listeners[0], nil
	}
	for _, ln := range listeners {
		_ = ln.Close()
	}
	return nil, crex.Fail(errInvalidSocket).
		Description(descListen).
		Reason("systemd passes %d sockets where one is expected", crex.Safe(len(listeners))).
		Recovery("Set one ListenStream in the socket unit of cruxd.").
		Blame(crex.BlameSystem).
		Err()
}
