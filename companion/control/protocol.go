package control

import (
	"net"
	"os"
	"path"

	"github.com/cruciblehq/crux/codec"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/xnet"
)

// File descriptors through which the agent hands a companion what it serves.
const (
	ListenerFD = 3 // The worker's listening socket.
	ConnFD     = 4 // The companion's end of its control connection to the agent.
	JournalFD  = 5 // Datagram socket connected to journald, where the companion writes its log.
)

// Format of the messages on the control connection.
const messageFormat = codec.JSON

// Name of a companion's cgroup, below its worker's cgroup.
const companionCgroupName = "companion"

// Returns the cgroup that a worker's companion runs in.
//
// The companion's cgroup sits below the worker's cgroup at workerCgroup.
// Because the companion has a cgroup of its own, the agent can kill the
// companion and every process it started without touching the worker's
// containers.
func CompanionCgroup(workerCgroup string) string {
	return path.Join(workerCgroup, companionCgroupName)
}

// Returns the companion's end of the control connection, from [ConnFD], and the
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

// Returns the socket connected to journald that the agent hands a companion,
// from [JournalFD].
//
// Fails with [ErrInvalidJournal] when [JournalFD] is not a Unix datagram socket.
func InheritJournal() (*net.UnixConn, error) {
	f := os.NewFile(JournalFD, "journal")
	defer f.Close()
	return journalOf(f)
}

// Returns the journald socket on a copy of f, a Unix datagram socket. The
// caller still closes f.
//
// Fails with [ErrInvalidJournal] when f is not one.
func journalOf(f *os.File) (*net.UnixConn, error) {
	conn, err := xnet.FileUnixConn(f, xnet.SocketDatagram)
	if err != nil {
		return nil, crex.Wrap(ErrInvalidJournal, err)
	}
	return conn, nil
}
