package supervisor

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"sync"

	"github.com/opencontainers/runtime-spec/specs-go"

	"github.com/cruciblehq/crux/cgroup"
	"github.com/cruciblehq/crux/companion"
	"github.com/cruciblehq/crux/companion/control"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/retry"
	"github.com/cruciblehq/crux/xnet"
	"github.com/cruciblehq/crux/xos"
)

// Description of errors from opening a socket.
const descOpenSocket = "failed to open a worker's socket"

// Permission mode of a worker's socket. Any user of the worker may open it,
// since the socket identifies the container, not the user.
const socketMode os.FileMode = 0o666

// Options of the mount of a socket directory in a worker container. The
// worker reads the socket and can change nothing else in the directory.
var mountOptions = []string{"rbind", "ro", "nosuid", "nodev", "noexec"}

// The socket through which one worker talks to its agent.
//
// The socket lives in a directory of its own, which is mounted in the worker's
// containers ([Socket.Mount]). The worker's companion serves it: the program
// cruxw, running in the cgroup [control.CompanionCgroup] names below the
// worker's cgroup, as a user and group of its own. The companion passes on
// what the worker reports, such as its readiness, over its control connection.
// A companion that exits on its own, or closes its control connection, is
// stopped with whatever it left in its cgroup, and started again, at once the
// first time and after growing delays while it keeps exiting soon after it
// starts. The agent keeps the listening socket open, so connections wait in
// the kernel while no companion accepts them. The socket also keeps the
// worker's names and the sockets of its DNS server ([Socket.ServeNames]),
// and hands them to each companion it starts.
type Socket struct {
	dir             string               // Directory on the instance that holds the socket.
	assigned        control.Assignment   // Worker the socket belongs to, as its companion is assigned it.
	companionCgroup string               // The companion's cgroup, as a path from the root of the cgroup hierarchy.
	id              uint32               // User and group ID of the companion.
	onReport        func(control.Report) // Receives reports the companion passes on from the worker.
	listener        *net.UnixListener    // Listening socket.
	connector       *Connector           // Connector that opened the socket, which holds the program, its arguments, and its restart delays.
	mu              sync.Mutex           // Guards process, names, packet, and stream, so names always reach the companion that runs.
	process         *process             // Companion process that serves the socket; nil while none runs.
	names           control.Names        // The worker's names, for its current container.
	packet          *os.File             // Datagram socket of the worker's DNS server; nil before the first names.
	stream          *os.File             // Listening stream socket of the worker's DNS server; nil before the first names.
	cancel          context.CancelFunc   // Ends the companion's supervision.
	supervised      chan struct{}        // Closed once the supervisor has returned.
}

// Opens a socket in dir (that must not exist) for the worker that assignment a
// identifies, and starts connector o's program to serve it as companionID. Each
// report the companion passes on from the worker goes to onReport. Whatever an
// earlier run of the agent left in the companion's cgroup is killed first. The
// records about the socket and its companion name the worker.
func openSocket(dir string, o *Connector, a control.Assignment, companionID uint32, onReport func(control.Report)) (*Socket, error) {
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
	s, err := listenSocket(dir, o, a, companionID)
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

// Kills whatever an earlier run left in the worker's companion's cgroup, listens
// in dir, and returns the socket, to be served as companionID. Nothing serves the
// socket yet.
func listenSocket(dir string, o *Connector, a control.Assignment, companionID uint32) (*Socket, error) {
	companionCgroup := control.CompanionCgroup(a.Cgroup)
	if err := killLeftovers(context.Background(), companionCgroup); err != nil {
		return nil, crex.From(err).
			Description(descOpenSocket).
			Err()
	}
	listener, err := listen(dir)
	if err != nil {
		return nil, err
	}
	return &Socket{
		dir:             dir,
		assigned:        a,
		companionCgroup: companionCgroup,
		id:              companionID,
		listener:        listener,
		connector:       o,
		supervised:      make(chan struct{}),
	}, nil
}

// Starts the socket's companion and supervises it under ctx, restarting it after
// delays.
//
// When the companion cannot start, the socket's listener and directory are released.
func (s *Socket) serve(ctx context.Context, delays *retry.Backoff) error {
	s.mu.Lock()
	p, err := s.startProcess(ctx)
	s.process = p
	s.mu.Unlock()
	if err != nil {
		_ = s.listener.Close()
		_ = os.RemoveAll(s.dir)
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	s.cancel = cancel
	go s.supervise(ctx, delays)
	return nil
}

// Has the worker's companion answer the worker's DNS queries from names, on the
// datagram socket packet and the listening stream socket stream.
//
// The agent calls it each time the worker's container starts, with sockets it
// opened in the container's network namespace. The socket takes over both
// files, and closes the previous ones, which belong to a container that has
// ended. It keeps the new ones, so a companion that starts again after an exit
// gets them too. A companion that exits while they are being sent misses them,
// and gets them when it starts again, so that failure is only logged, at
// debug level. Records carry ctx's log attributes. Fails with
// [control.ErrInvalidNames] when names are not valid.
func (s *Socket) ServeNames(ctx context.Context, names control.Names, packet, stream *os.File) error {
	if err := names.Validate(); err != nil {
		_ = packet.Close()
		_ = stream.Close()
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closeDNSSockets()
	s.names, s.packet, s.stream = names, packet, stream
	if s.process == nil {
		return nil
	}
	if err := s.process.conn.SendNames(names, packet, stream); err != nil {
		slog.DebugContext(ctx, "names not passed to the worker's companion, which gets them when it starts again",
			"error", err,
		)
	}
	return nil
}

// Closes the sockets of the worker's DNS server, if it has any. The caller
// holds s.mu.
func (s *Socket) closeDNSSockets() {
	if s.packet != nil {
		_ = s.packet.Close()
		_ = s.stream.Close()
	}
	s.packet, s.stream = nil, nil
}

// Kills whatever is left in a companion's cgroup, waits up to [killTimeout]
// for it to exit, and deletes the cgroup.
//
// The next companion starts in a new cgroup, since some kernels go on killing
// every process later started into a cgroup that was killed.
func killLeftovers(ctx context.Context, companionCgroup string) error {
	ctx, cancel := context.WithTimeout(ctx, killTimeout)
	defer cancel()
	if err := cgroup.Kill(ctx, companionCgroup); err != nil {
		return err
	}
	return cgroup.Delete(companionCgroup)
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
	path := filepath.Join(dir, companion.SocketName)
	listener, err := xnet.ListenUnix(path, socketMode)
	if err != nil {
		_ = os.RemoveAll(dir)
		return nil, crex.From(err).
			Description(descOpenSocket).
			Err()
	}
	return listener, nil
}

// Returns the mount that places the socket at [companion.SocketPath] in a
// container of the worker.
func (s *Socket) Mount() specs.Mount {
	return specs.Mount{
		Destination: companion.SocketDir,
		Type:        "bind",
		Source:      s.dir,
		Options:     mountOptions,
	}
}

// Stops supervising the companion and stops it, kills whatever is left in its
// cgroup and deletes the cgroup, closes the socket, and removes the socket's
// directory. No process runs as the companion's ID afterwards.
//
// Every step runs even when an earlier one fails, and the failures are joined.
func (s *Socket) Close() error {
	s.cancel()
	<-s.supervised
	var errs []error
	s.mu.Lock()
	if s.process != nil {
		errs = append(errs, s.process.stop(), s.process.conn.Close())
	}
	s.closeDNSSockets()
	s.mu.Unlock()
	errs = append(errs, killLeftovers(context.Background(), s.companionCgroup), s.listener.Close())
	if err := os.RemoveAll(s.dir); err != nil {
		errs = append(errs, crex.From(crex.Explain(err)).
			Reason("directory %s could not be removed", s.dir).
			Err())
	}
	return crex.From(errors.Join(errs...)).
		Description("failed to close a worker's socket").
		Err()
}
