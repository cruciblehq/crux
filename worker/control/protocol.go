package control

import (
	"net"
	"os"
	"path"

	"github.com/cruciblehq/crux/codec"
	"github.com/cruciblehq/crux/crex"
)

// File descriptors through which the agent hands a server what it serves.
const (
	ListenerFD = 3 // The worker's listening socket.
	ConnFD     = 4 // The server's end of its control connection to the agent.
	JournalFD  = 5 // Datagram socket connected to journald, where the server writes its log.
)

// Format of the messages on the control connection.
const messageFormat = codec.JSON

// Name of a server's cgroup, below its worker's cgroup.
const serverCgroupName = "server"

// Returns the cgroup that a worker's server runs in.
//
// The server's cgroup sits below the worker's cgroup at workerCgroup. Because
// the server has a cgroup of its own, the agent can kill the server and every
// process it started without touching the worker's containers.
func ServerCgroup(workerCgroup string) string {
	return path.Join(workerCgroup, serverCgroupName)
}

// Returns the server's end of the control connection, from [ConnFD], and the
// worker's listening socket, from [ListenerFD].
//
// Fails with [ErrInvalidConn] when [ConnFD] is not the end of a control
// connection.
func Inherit() (*Conn, net.Listener, error) {
	f := os.NewFile(ConnFD, "control")
	defer f.Close()
	ctl, err := inheritConn(f)
	if err != nil {
		return nil, nil, err
	}
	lf := os.NewFile(ListenerFD, "listener")
	defer lf.Close()
	listener, err := net.FileListener(lf)
	if err != nil {
		_ = ctl.Close()
		return nil, nil, crex.From(crex.Explain(err)).
			Reason("file descriptor %d is not a listening socket", crex.Safe(ListenerFD)).
			Err()
	}
	return ctl, listener, nil
}

// Returns the socket connected to journald that the agent hands a server, from
// [JournalFD].
//
// Fails with [ErrInvalidJournal] when [JournalFD] is not a connected Unix
// datagram socket.
func InheritJournal() (*net.UnixConn, error) {
	f := os.NewFile(JournalFD, "journal")
	defer f.Close()
	return journalOf(f)
}

// Returns the journald socket on a copy of f, a connected Unix datagram
// socket. The caller still closes f.
//
// Fails with [ErrInvalidJournal] when f is not one.
func journalOf(f *os.File) (*net.UnixConn, error) {
	c, err := net.FileConn(f)
	if err != nil {
		return nil, crex.From(crex.Explain(err)).
			Is(ErrInvalidJournal).
			Reason("file descriptor %d is not a socket", crex.Safe(f.Fd())).
			Err()
	}
	conn, ok := c.(*net.UnixConn)
	if !ok || conn.LocalAddr().Network() != "unixgram" {
		_ = c.Close()
		return nil, crex.Newf(ErrInvalidJournal, "file descriptor %d is not a Unix datagram socket", crex.Safe(f.Fd()))
	}
	return conn, nil
}
