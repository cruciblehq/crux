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
const descOpenSocket = "cannot open a worker's socket"

// Permission mode of a worker's socket. Any user of the worker may open it,
// since the socket identifies the container, not the user.
const socketMode os.FileMode = 0o666

// Options of the mount of a socket directory in a worker container. The
// worker reads the socket and can change nothing else in the directory.
var mountOptions = []string{"rbind", "ro", "nosuid", "nodev", "noexec"}

// The socket through which one worker talks to its agent.
//
// The socket lives in a directory of its own, which is mounted in the worker's
// containers ([Socket.Mount]). The worker's server serves it: the program cruxw,
// running in the cgroup [control.ServerCgroup] names below the worker's cgroup,
// as a user and group of its own. The server passes on what the worker reports,
// such as its readiness, over its control connection. A server that exits on
// its own, or closes its control connection, is stopped with whatever it left
// in its cgroup, and started again, at once the first time and after growing
// delays while it keeps exiting soon after it starts. The agent keeps the
// listening socket open, so connections wait in the kernel while no server
// accepts them. Only the supervisor changes process while it runs.
// [Socket.Close] reads it once the supervisor has returned.
type Socket struct {
	dir          string               // Directory on the instance that holds the socket.
	assigned     control.Assignment   // Worker the socket belongs to, as its server is assigned it.
	serverCgroup string               // The server's cgroup, as a path from the root of the cgroup hierarchy.
	id           uint32               // User and group ID of the server.
	onReport     func(control.Report) // Receives reports the server passes on from the worker.
	listener     *net.UnixListener    // Listening socket.
	connector    *Connector           // Connector that opened the socket, which holds the program, its arguments, and its restart delays.
	process      *process             // Server process that serves the socket; nil while none runs.
	cancel       context.CancelFunc   // Ends the server's supervision.
	supervised   chan struct{}        // Closed once the supervisor has returned.
}

// Opens a socket in dir (that must not exist) for the worker that assignment a
// identifies, and starts connector o's program to serve it as serverID. Each
// report the server passes on from the worker goes to onReport. Whatever an
// earlier run of the agent left in the server's cgroup is killed first. The
// records about the socket and its server name the worker.
func openSocket(dir string, o *Connector, a control.Assignment, serverID uint32, onReport func(control.Report)) (*Socket, error) {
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
	s, err := listenSocket(dir, o, a, serverID)
	if err != nil {
		return nil, err
	}
	s.onReport = onReport
	ctx := crex.WithLogAttrs(context.Background(), a.Identity.LogAttrs()...)
	if err := s.serve(ctx, delays); err != nil {
		return nil, err
	}
	slog.DebugContext(ctx, "worker's socket opened", "directory", dir)
	return s, nil
}

// Kills whatever an earlier run left in the worker's server's cgroup, listens
// in dir, and returns the socket, to be served as serverID. Nothing serves the
// socket yet.
func listenSocket(dir string, o *Connector, a control.Assignment, serverID uint32) (*Socket, error) {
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
	return &Socket{
		dir:          dir,
		assigned:     a,
		serverCgroup: serverCgroup,
		id:           serverID,
		listener:     listener,
		connector:    o,
		supervised:   make(chan struct{}),
	}, nil
}

// Starts the socket's server and supervises it under ctx, restarting it after
// delays.
//
// When the server cannot start, the socket's listener and directory are released.
func (s *Socket) serve(ctx context.Context, delays *retry.Backoff) error {
	p, err := s.startProcess(ctx)
	if err != nil {
		_ = s.listener.Close()
		_ = os.RemoveAll(s.dir)
		return err
	}
	s.process = p
	ctx, cancel := context.WithCancel(ctx)
	s.cancel = cancel
	go s.supervise(ctx, delays)
	return nil
}

// Kills whatever is left in a server's cgroup, waits up to [killTimeout]
// for it to exit, and removes the cgroup.
//
// The next server starts in a new cgroup, since some kernels go on killing
// every process later started into a cgroup that was killed.
func killLeftovers(ctx context.Context, serverCgroup string) error {
	ctx, cancel := context.WithTimeout(ctx, killTimeout)
	defer cancel()
	if err := cgroup.Kill(ctx, serverCgroup); err != nil {
		return err
	}
	return cgroup.Remove(serverCgroup)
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
			Reason("directory %s could not be created", dir).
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
			Reason("socket %s could not be created", path).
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
// cgroup and removes the cgroup, closes the socket, and removes the socket's
// directory. No process runs as the server's ID afterwards.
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
			Reason("directory %s could not be removed", s.dir).
			Err())
	}
	return crex.From(errors.Join(errs...)).
		Description("cannot close a worker's socket").
		Err()
}
