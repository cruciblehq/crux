package supervisor

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"os"
	"path/filepath"

	"github.com/opencontainers/runtime-spec/specs-go"

	"github.com/cruciblehq/crux/cgroup"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/retry"
	"github.com/cruciblehq/crux/worker"
	"github.com/cruciblehq/crux/worker/control"
	"github.com/cruciblehq/crux/xos"
)

// Description of errors from opening a socket.
const descOpenSocket = "cannot open the socket of a worker"

// Permission mode of the socket of a worker. Any user of the worker may open
// it, since the socket identifies the container, not the user.
const socketMode os.FileMode = 0o666

// Options of the mount of a socket directory in a worker container. The
// worker reads the socket and can change nothing else in the directory.
var mountOptions = []string{"rbind", "ro", "nosuid", "nodev", "noexec"}

// The socket through which one worker talks to its agent.
//
// The socket lives in a directory of its own, which is mounted into the
// worker's containers ([Socket.Mount]). The worker's server serves it: the
// program cruxw, running in the cgroup [control.ServerCgroup] names below
// the cgroup of the worker, as a user and group of its own. A server that
// exits on its own, or closes its control connection, is stopped with
// whatever it left in its cgroup, and started again after a delay. The agent
// keeps the listening socket open, so connections wait in the kernel while no
// server accepts them.
//
// Only the supervisor changes process while it runs. [Socket.Close] reads it
// once the supervisor has returned.
type Socket struct {
	dir          string             // Directory on the instance that holds the socket.
	assigned     control.Assignment // Worker the socket belongs to, as its server is assigned it.
	serverCgroup string             // Cgroup of the server, as a path from the root of the cgroup hierarchy.
	id           uint32             // User and group ID of the server.
	listener     *net.UnixListener  // Listening socket.
	opener       *Opener            // Opener of the socket, which holds the program, its arguments, and its restart delays.
	logger       *slog.Logger       // Receives the failures of the server, naming the worker.
	process      *process           // Server process that serves the socket; nil while none runs.
	cancel       context.CancelFunc // Ends the supervision of the server.
	supervised   chan struct{}      // Closed once the supervisor has returned.
}

// Opens a socket in dir, a directory that must not exist, for the worker of a,
// and starts the program of o to serve it.
//
// Whatever an earlier run of the agent left in the cgroup of the server is
// killed first.
func openSocket(dir string, o *Opener, a control.Assignment) (*Socket, error) {
	if err := a.Validate(); err != nil {
		return nil, err
	}
	delays, err := retry.NewBackoff(o.restarts, restartReset)
	if err != nil {
		return nil, crex.From(err).
			Description(descOpenSocket).
			Blame(crex.BlameDeveloper).
			Err()
	}
	serverCgroup := control.ServerCgroup(a.Cgroup)
	if err := killLeftovers(context.Background(), serverCgroup); err != nil {
		return nil, crex.From(err).
			Description(descOpenSocket).
			Err()
	}
	listener, err := listen(dir)
	if err != nil {
		return nil, err
	}
	s := &Socket{
		dir:          dir,
		assigned:     a,
		serverCgroup: serverCgroup,
		id:           o.ids.take(),
		listener:     listener,
		opener:       o,
		logger:       o.logger.With("worker", a.Identity),
		supervised:   make(chan struct{}),
	}
	p, err := s.startProcess()
	if err != nil {
		o.ids.release(s.id)
		_ = listener.Close()
		_ = os.RemoveAll(dir)
		return nil, err
	}
	s.process = p
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	go s.supervise(ctx, delays)
	return s, nil
}

// Kills whatever is left in the cgroup of a server, and waits up to
// [killTimeout] for it to exit.
func killLeftovers(ctx context.Context, serverCgroup string) error {
	ctx, cancel := context.WithTimeout(ctx, killTimeout)
	defer cancel()
	return cgroup.Kill(ctx, serverCgroup)
}

// Creates dir, a directory that must not exist, and listens on a socket in it
// that every user may open.
//
// The directory is readable by every user but written only by its owner, so no
// worker can create or replace a socket in it. It is removed when the socket
// cannot be created.
func listen(dir string) (*net.UnixListener, error) {
	if err := os.Mkdir(dir, xos.DefaultDirMode); err != nil {
		return nil, crex.From(crex.Explain(err)).
			Description(descOpenSocket).
			Reason("the directory %s could not be created", dir).
			Err()
	}
	path := filepath.Join(dir, worker.SocketName)
	listener, err := net.ListenUnix("unix", &net.UnixAddr{
		Name: path,
		Net:  "unix",
	})
	if err == nil {
		if err = os.Chmod(path, socketMode); err != nil {
			_ = listener.Close()
		}
	}
	if err != nil {
		_ = os.RemoveAll(dir)
		return nil, crex.From(crex.Explain(err)).
			Description(descOpenSocket).
			Reason("the socket %s could not be created", path).
			Err()
	}
	return listener, nil
}

// Returns the mount that places the socket at [worker.SocketPath] in a
// container of the worker.
func (s *Socket) Mount() specs.Mount {
	return specs.Mount{
		Destination: worker.SocketDir,
		Type:        "bind",
		Source:      s.dir,
		Options:     mountOptions,
	}
}

// Stops supervising the server and stops it, kills whatever is left in its
// cgroup, closes the socket, removes the directory of the socket and the
// cgroup of the server, and frees the server's user ID.
//
// Every step runs even when an earlier one fails, and the failures are joined.
func (s *Socket) Close() error {
	s.cancel()
	<-s.supervised
	var errs []error
	if s.process != nil {
		errs = append(errs, s.process.stop(), s.process.conn.Close())
	}
	errs = append(errs, killLeftovers(context.Background(), s.serverCgroup), s.listener.Close())
	if err := os.RemoveAll(s.dir); err != nil {
		errs = append(errs, crex.From(crex.Explain(err)).
			Reason("the directory %s could not be removed", s.dir).
			Err())
	}
	errs = append(errs, cgroup.Remove(s.serverCgroup))
	s.opener.ids.release(s.id)
	return crex.From(errors.Join(errs...)).
		Description("cannot close the socket of a worker").
		Err()
}
