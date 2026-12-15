package supervisor

import (
	"crypto/rand"
	"log/slog"
	"net"
	"os"
	"path/filepath"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest"
	"github.com/cruciblehq/crux/retry"
	"github.com/cruciblehq/crux/worker"
	"github.com/cruciblehq/crux/worker/control"
	"github.com/cruciblehq/crux/xos"
)

// Description of errors from [NewOpener].
const descCreateOpener = "cannot prepare the sockets of the workers"

// Opens the socket of each worker on the instance.
//
// The socket of each worker lives in a directory of its own under dir, and the
// worker's server, the program cruxw, serves it. Each server gets a user and
// group ID of its own from the pool, and a socket connected to journald at
// journal for its log. Sockets do not outlive the agent, so whatever an earlier
// run left in dir is removed when the opener is created.
type Opener struct {
	dir      string         // Directory that holds the directory of each socket.
	program  string         // Path of the program that serves each socket.
	args     []string       // Arguments the program is started with, after its path.
	journal  string         // Path of the datagram socket of journald.
	ids      *idPool        // User and group IDs of the servers.
	restarts retry.Strategy // Delay before each restart of a server that exits.
	logger   *slog.Logger   // Receives the failures of the servers.
}

// Creates the opener, with the sockets of the workers under dir, each served
// by the program at program, started with args, and writing its log to the
// journald socket at journal.
//
// dir is created again, empty, and reachable only by the current user. A
// server that exits on its own is started again, and its exit goes to logger.
// A nil logger discards it.
func NewOpener(dir, program string, args []string, journal string, logger *slog.Logger) (*Opener, error) {
	restarts, err := retry.NewExponential(minRestartDelay, 2, maxRestartDelay)
	if err != nil {
		return nil, crex.From(err).
			Description(descCreateOpener).
			Blame(crex.BlameDeveloper).
			Err()
	}
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	if err := os.RemoveAll(dir); err != nil {
		return nil, crex.From(crex.Explain(err)).
			Description(descCreateOpener).
			Reason("the directory %s could not be emptied", dir).
			Err()
	}
	if err := os.MkdirAll(dir, xos.OwnerDirMode); err != nil {
		return nil, crex.From(crex.Explain(err)).
			Description(descCreateOpener).
			Reason("the directory %s could not be created", dir).
			Err()
	}
	return &Opener{
		dir:      dir,
		program:  program,
		args:     args,
		journal:  journal,
		ids:      newIDPool(),
		restarts: restarts,
		logger:   logger,
	}, nil
}

// Returns the directory that holds the directory of each socket.
func (o *Opener) Dir() string {
	return o.dir
}

// Returns a new socket connected to journald, for the log of a server. The
// caller closes it.
func (o *Opener) dialJournal() (*os.File, error) {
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
// cgroupPath is the cgroup of the worker, as a path from the root of the
// cgroup hierarchy, and holds a cgroup for each container of the worker. The
// server runs in a cgroup of its own below it ([control.ServerCgroup]), and
// answers only processes in the other cgroups below it.
func (o *Opener) Open(id manifest.BlueprintID, replica manifest.Replica, w manifest.Worker, cgroupPath string) (*Socket, error) {
	a := control.Assignment{
		Identity: worker.Identity{
			Blueprint: id,
			Service:   replica.Service,
			Replica:   replica.ID,
			Worker:    w.Name,
		},
		Cgroup: cgroupPath,
	}
	return openSocket(filepath.Join(o.dir, rand.Text()), o, a)
}
