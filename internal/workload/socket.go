package workload

import (
	"errors"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"

	"github.com/opencontainers/runtime-spec/specs-go"

	"github.com/cruciblehq/crux/cruxd/cgroup"
	"github.com/cruciblehq/crux/spec/workload"
	"github.com/cruciblehq/crux/utils/codec"
	"github.com/cruciblehq/crux/utils/crex"
	"github.com/cruciblehq/crux/utils/file"
)

// Descriptions of errors from sockets.
const (
	descOpenSocket  = "cannot open the socket of a worker"
	descCloseSocket = "cannot close the socket of a worker"
)

// Permission mode of the socket of a worker. Any user of the worker may open
// it, since the socket identifies the container, not the user.
const socketMode os.FileMode = 0o666

// Options of the mount of a socket directory in a worker container. The
// worker reads the socket and can change nothing else in the directory.
var mountOptions = []string{"rbind", "ro", "nosuid", "nodev", "noexec"}

// Path that opens the program of the current process, even when its file was
// replaced after the process started.
const selfExecutable = "/proc/self/exe"

// Name a companion runs under, as the first argument of its command line.
const companionName = "cruxd"

// The socket through which one worker talks to its agent.
//
// The socket lives in a directory of its own, which is mounted into the
// worker's containers ([Socket.Mount]). A companion serves it: a process that
// runs [RunCompanion] in a cgroup of its own below the cgroup of the worker.
// The agent keeps the listening socket open, so connections wait in the
// kernel while no companion accepts them.
type Socket struct {
	dir       string            // Directory on the instance that holds the socket.
	identity  workload.Identity // Worker the socket belongs to.
	cgroup    string            // Cgroup of the companion, as a path from the root of the cgroup hierarchy.
	listener  *net.UnixListener // Listening socket.
	channel   *channel          // The agent's end of the channel to the companion.
	companion *exec.Cmd         // Companion process.
	exited    chan struct{}     // Closed once the companion has exited.
	closing   atomic.Bool       // Whether Close stopped the companion.
}

// Opens a socket in dir, a directory that must not exist, for the worker of a,
// and starts its companion.
func openSocket(dir string, a assignment) (*Socket, error) {
	if err := a.Validate(); err != nil {
		return nil, err
	}
	listener, err := listen(dir)
	if err != nil {
		return nil, err
	}
	s := &Socket{
		dir:      dir,
		identity: a.Identity,
		cgroup:   cgroup.Companion(a.Cgroup),
		listener: listener,
		exited:   make(chan struct{}),
	}
	if err := s.startCompanion(a); err != nil {
		_ = listener.Close()
		_ = os.RemoveAll(dir)
		return nil, err
	}
	return s, nil
}

// Creates dir, a directory that must not exist, and listens on a socket in it
// that every user may open.
//
// The directory is readable by every user but written only by its owner, so no
// worker can create or replace a socket in it. It is removed when the socket
// cannot be created.
func listen(dir string) (*net.UnixListener, error) {
	if err := os.Mkdir(dir, file.DefaultDirMode); err != nil {
		return nil, crex.From(crex.Explain(err)).
			Description(descOpenSocket).
			Reason("the directory %s could not be created", dir).
			Err()
	}
	path := filepath.Join(dir, workload.SocketName)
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

// Returns the directory on the instance that holds the socket.
func (s *Socket) Dir() string {
	return s.dir
}

// Returns the mount that places the socket at [workload.SocketPath] in a
// container of the worker.
func (s *Socket) Mount() specs.Mount {
	return specs.Mount{
		Destination: workload.SocketDir,
		Type:        "bind",
		Source:      s.dir,
		Options:     mountOptions,
	}
}

// Stops the companion, closes the socket, and removes the directory of the
// socket and the cgroup of the companion.
func (s *Socket) Close() error {
	if err := s.stopCompanion(); err != nil {
		return err
	}
	closeErr := errors.Join(s.channel.Close(), s.listener.Close())
	if err := os.RemoveAll(s.dir); err != nil {
		return crex.From(crex.Explain(err)).
			Description(descCloseSocket).
			Reason("the directory %s could not be removed", s.dir).
			Err()
	}
	if err := cgroup.Remove(s.cgroup); err != nil {
		return crex.From(err).
			Description(descCloseSocket).
			Err()
	}
	return crex.From(closeErr).
		Description(descCloseSocket).
		Err()
}

// Starts the companion, and sends it the worker of a over a new channel.
func (s *Socket) startCompanion(a assignment) error {
	ours, theirs, err := newChannel(a)
	if err != nil {
		return err
	}
	cmd, err := s.spawn(theirs)
	_ = theirs.Close()
	if err != nil {
		_ = ours.Close()
		return err
	}
	s.channel = ours
	s.companion = cmd
	go s.watch()
	return nil
}

// Returns the two ends of a new channel to a companion, with the worker of a
// sent over it.
func newChannel(a assignment) (*channel, *channel, error) {
	msg, err := codec.Encode(a, channelFormat)
	if err != nil {
		return nil, nil, crex.From(err).
			Description(descOpenSocket).
			Blame(crex.BlameDeveloper).
			Err()
	}
	ours, theirs, err := channelPair()
	if err != nil {
		return nil, nil, crex.From(err).
			Description(descOpenSocket).
			Err()
	}
	if err := ours.send(msg); err != nil {
		_ = ours.Close()
		_ = theirs.Close()
		return nil, nil, crex.From(err).
			Description(descOpenSocket).
			Err()
	}
	return ours, theirs, nil
}

// Starts the companion in its cgroup, with copies of the listening socket and
// of ch.
func (s *Socket) spawn(ch *channel) (*exec.Cmd, error) {
	files, err := s.companionFiles(ch)
	if err != nil {
		return nil, err
	}
	defer closeFiles(files)
	if err := cgroup.Create(s.cgroup); err != nil {
		return nil, crex.From(err).
			Description(descOpenSocket).
			Err()
	}
	cmd := &exec.Cmd{
		Path:       selfExecutable,
		Args:       []string{companionName, CompanionCommand},
		Env:        []string{},
		Dir:        "/",
		Stderr:     os.Stderr,
		ExtraFiles: files,
	}
	if err := cgroup.Start(cmd, s.cgroup); err != nil {
		_ = cgroup.Remove(s.cgroup)
		return nil, crex.From(err).
			Description(descOpenSocket).
			Err()
	}
	return cmd, nil
}

// Returns copies of the listening socket and of ch, which the companion finds
// as [listenerFD] and [channelFD].
func (s *Socket) companionFiles(ch *channel) ([]*os.File, error) {
	listener, err := s.listener.File()
	if err != nil {
		return nil, crex.From(crex.Explain(err)).
			Description(descOpenSocket).
			Err()
	}
	end, err := ch.file()
	if err != nil {
		_ = listener.Close()
		return nil, crex.From(err).
			Description(descOpenSocket).
			Err()
	}
	return []*os.File{listener, end}, nil
}

// Closes files, which a started process holds copies of.
func closeFiles(files []*os.File) {
	for _, f := range files {
		_ = f.Close()
	}
}

// Waits for the companion to exit, and logs an exit that [Socket.Close] did
// not cause.
func (s *Socket) watch() {
	err := s.companion.Wait()
	close(s.exited)
	if s.closing.Load() {
		return
	}
	b := crex.From(err)
	if err == nil {
		b = crex.Fail(nil).
			Reason("the companion exited while its channel was open").
			Blame(crex.BlameDeveloper)
	}
	failure := b.Description("the companion of a worker exited").Err()
	crex.LogError(slog.Default(), failure, identityAttrs(s.identity)...)
}

// Kills the companion and waits for it to exit.
func (s *Socket) stopCompanion() error {
	s.closing.Store(true)
	if err := s.companion.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return crex.From(err).
			Description(descCloseSocket).
			Reason("the companion could not be stopped").
			Err()
	}
	<-s.exited
	return nil
}
