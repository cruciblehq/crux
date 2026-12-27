package supervisor

import (
	"crypto/rand"
	"log/slog"
	"net"
	"os"
	"path/filepath"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest/bundle"
	"github.com/cruciblehq/crux/retry"
	"github.com/cruciblehq/crux/worker"
	"github.com/cruciblehq/crux/worker/control"
	"github.com/cruciblehq/crux/xos"
)

// Description of errors from [OpenConnector].
const descCreateConnector = "cannot prepare the sockets of the workers"

// User ID of root.
const rootID = 0

// Datagram socket journald takes native entries on.
const journalSocket = "/run/systemd/journal/socket"

// Connects each worker on the instance to the agent, through a socket of its own.
//
// Each worker's socket lives in a directory under dir, and the worker's server,
// cruxw, serves it. Each server runs as the user and group ID its caller gives,
// and gets a socket connected to journald for its log. Sockets do not outlive
// the agent, so whatever an earlier run left in dir is removed when the
// connector is created.
type Connector struct {
	dir      string         // Directory that holds each socket's directory.
	program  string         // Path of the program that serves each socket.
	args     []string       // Arguments the program is started with, after its path.
	journal  string         // Path of journald's datagram socket.
	restarts retry.Strategy // Delay before each restart of a server that exits.
	logger   *slog.Logger   // Server logger.
}

// Creates the connector, with the workers' sockets under dir, each served by the
// program at program, started with args, and writing its log to journald.
//
// dir is reset: created again, empty, and reachable only by the current user.
// A server that exits on its own is started again, and its exit goes to logger.
// A nil logger discards it.
func OpenConnector(dir, program string, args []string, logger *slog.Logger) (*Connector, error) {
	return openJournaledConnector(dir, program, args, journalSocket, logger)
}

// Creates the connector as [OpenConnector] does, with the servers writing their
// log to the journald socket at journal.
func openJournaledConnector(dir, program string, args []string, journal string, logger *slog.Logger) (*Connector, error) {
	restarts, err := retry.NewExponential(minRestartDelay, 2, maxRestartDelay)
	if err != nil {
		return nil, crex.From(err).
			Description(descCreateConnector).
			Blame(crex.BlameDeveloper).
			Err()
	}
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	if err := resetDir(dir); err != nil {
		return nil, err
	}
	return &Connector{
		dir:      dir,
		program:  program,
		args:     args,
		journal:  journal,
		restarts: restarts,
		logger:   logger,
	}, nil
}

// Removes dir with everything in it, and creates it again, empty and reachable
// only by the current user.
func resetDir(dir string) error {
	if err := os.RemoveAll(dir); err != nil {
		return crex.From(crex.Explain(err)).
			Description(descCreateConnector).
			Reason("directory %s could not be removed", dir).
			Err()
	}
	if err := os.MkdirAll(dir, xos.OwnerDirMode); err != nil {
		return crex.From(crex.Explain(err)).
			Description(descCreateConnector).
			Reason("directory %s could not be created", dir).
			Err()
	}
	return nil
}

// Returns the directory that holds each socket's directory.
func (o *Connector) Dir() string {
	return o.dir
}

// Returns a new socket connected to journald, for a server's log. The caller
// closes it.
func (o *Connector) dialJournal() (*os.File, error) {
	conn, err := net.DialUnix("unixgram", nil, &net.UnixAddr{
		Name: o.journal,
		Net:  "unixgram",
	})
	if err != nil {
		return nil, crex.From(crex.Explain(err)).
			Description("cannot connect a server to journald").
			Reason("journald does not answer at %s", o.journal).
			Err()
	}
	defer conn.Close()
	f, err := conn.File()
	if err != nil {
		return nil, crex.From(crex.Explain(err)).
			Description("cannot connect a server to journald").
			Err()
	}
	return f, nil
}

// Opens a socket for worker w of replica in blueprint id, and starts the
// server that serves it.
//
// cgroupPath is the worker's cgroup, as a path from the root of the cgroup
// hierarchy, and holds a cgroup for each worker. The server runs in a cgroup
// of its own below it ([control.ServerCgroup]), and answers only processes in
// the other cgroups below it. It runs as serverID, which no other process may
// use. Each report the server passes on from the worker goes to onReport, one
// at a time. Fails with [ErrInvalidUserID] when serverID is root's.
func (o *Connector) Open(id bundle.BlueprintID, replica bundle.Replica, w bundle.Worker, cgroupPath string, serverID uint32, onReport func(control.Report)) (*Socket, error) {
	if serverID == rootID {
		return nil, crex.Fail(ErrInvalidUserID).
			Description(descOpenSocket).
			Reason("the server of a socket would run as root").
			Err()
	}
	if onReport == nil {
		return nil, crex.Fail(nil).
			Description(descOpenSocket).
			Reason("no function receives the reports of the worker").
			Blame(crex.BlameDeveloper).
			Err()
	}
	a := control.Assignment{
		Identity: worker.Identity{
			Blueprint: id,
			Service:   replica.Service,
			Replica:   replica.ID,
			Worker:    w.Name,
		},
		Cgroup: cgroupPath,
	}
	return openSocket(filepath.Join(o.dir, rand.Text()), o, a, serverID, onReport)
}
