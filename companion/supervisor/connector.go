package supervisor

import (
	"crypto/rand"
	"net"
	"os"
	"path/filepath"

	"github.com/cruciblehq/crux/companion"
	"github.com/cruciblehq/crux/companion/control"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest/bundle"
	"github.com/cruciblehq/crux/retry"
	"github.com/cruciblehq/crux/xos"
)

// Description of errors from [OpenConnector].
const descCreateConnector = "failed to prepare the workers' sockets"

// User ID of root.
const rootID = 0

// Datagram socket journald takes native entries on.
const journalSocket = "/run/systemd/journal/socket"

// Connects each worker on the instance to the agent, through a socket of its own.
//
// Each worker's socket lives in a directory under dir, and the worker's
// companion, cruxw, serves it. Each companion runs as the user and group
// ID its caller gives, and gets a socket connected to journald for its log.
// Sockets do not outlive the agent, so whatever an earlier run left in dir
// is removed when the connector is created.
type Connector struct {
	dir      string         // Directory that holds each socket's directory.
	program  string         // Path of the program that serves each socket.
	args     []string       // Arguments the program is started with, after its path.
	journal  string         // Path of journald's datagram socket.
	restarts retry.Strategy // Delay before each restart of a companion that exits.
}

// Creates the connector, with the workers' sockets under dir, each served by
// the program at program, started with args, and writing its log to journald.
//
// dir is reset: created again, empty, and reachable only by the current user.
// A companion that exits on its own is started again, and its exit is logged.
func OpenConnector(dir, program string, args []string) (*Connector, error) {
	return openJournaledConnector(dir, program, args, journalSocket)
}

// Creates the connector as [OpenConnector] does, with the companions writing
// their log to the journald socket at journal.
func openJournaledConnector(dir, program string, args []string, journal string) (*Connector, error) {
	restarts, err := retry.NewExponential(minRestartDelay, 2, maxRestartDelay)
	if err != nil {
		return nil, crex.From(err).
			Description(descCreateConnector).
			Blame(crex.BlameDeveloper).
			Err()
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

// Returns a new socket connected to journald, for a companion's log. The caller
// closes it.
func (o *Connector) dialJournal() (*os.File, error) {
	conn, err := net.DialUnix("unixgram", nil, &net.UnixAddr{
		Name: o.journal,
		Net:  "unixgram",
	})
	if err != nil {
		return nil, crex.From(crex.Explain(err)).
			Description("failed to connect a companion to journald").
			Reason("journald does not answer at %s", o.journal).
			Err()
	}
	defer conn.Close()
	f, err := conn.File()
	if err != nil {
		return nil, crex.From(crex.Explain(err)).
			Description("failed to connect a companion to journald").
			Err()
	}
	return f, nil
}

// Opens a socket for one worker of a blueprint, and starts the companion that
// serves it.
//
// The companion runs in a cgroup of its own below it ([control.CompanionCgroup]),
// and only answers processes in the worker's other cgroups, which are its
// containers. cgroupPath is the worker's cgroup. The companion runs as
// companionID, an ID no other process uses. Whatever the worker reports
// through the socket is handed to onReport, one report at a time. Fails
// with [ErrInvalidUserID] when companionID is root's.
func (o *Connector) Open(id bundle.BlueprintID, replica bundle.Replica, w bundle.Worker, cgroupPath string, companionID uint32, onReport func(control.Report)) (*Socket, error) {
	if companionID == rootID {
		return nil, crex.Fail(ErrInvalidUserID).
			Description(descOpenSocket).
			Reason("a socket's companion would run as root").
			Err()
	}
	if onReport == nil {
		return nil, crex.Fail(nil).
			Description(descOpenSocket).
			Reason("no function receives the worker's reports").
			Blame(crex.BlameDeveloper).
			Err()
	}
	a := control.Assignment{
		Identity: companion.WorkerIdentity{
			Blueprint: id,
			Service:   replica.Service,
			Replica:   replica.ID,
			Worker:    w.Name,
		},
		Cgroup: cgroupPath,
	}
	return openSocket(filepath.Join(o.dir, rand.Text()), o, a, companionID, onReport)
}
