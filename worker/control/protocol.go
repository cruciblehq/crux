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
	ListenerFD = 3 // Listening socket of the worker.
	ControlFD  = 4 // The server's end of its control connection to the agent.
)

// Format of the messages on the control connection.
const messageFormat = codec.JSON

// Name of the cgroup of a server, below the cgroup of its worker.
const serverCgroupName = "server"

// Returns the cgroup of the server of the worker whose cgroup is
// workerCgroup.
func ServerCgroup(workerCgroup string) string {
	return path.Join(workerCgroup, serverCgroupName)
}

// Returns what the agent hands a server: the server's end of the control
// connection, from [ControlFD], and the listening socket of the worker, from
// [ListenerFD].
//
// Fails with [ErrInvalidControl] when [ControlFD] is not the end of a control
// connection.
func Inherit() (*Control, net.Listener, error) {
	f := os.NewFile(ControlFD, "control")
	defer f.Close()
	ctl, err := inheritControl(f)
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
