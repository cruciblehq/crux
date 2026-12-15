package supervisor

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"syscall"
	"time"

	"github.com/cruciblehq/crux/cgroup"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/retry"
	"github.com/cruciblehq/crux/worker/control"
)

// Restart delays of a server that exits on its own.
const (
	minRestartDelay = time.Second // Delay before starting a server again the first time it exits.
	maxRestartDelay = time.Minute // Longest delay before starting a server again.
	restartReset    = time.Minute // Time a server stays started after which the delay starts over.
)

// Time a server gets to exit once asked to stop, after which it is killed.
// cruxw gives the requests in progress 10 seconds to finish, so this leaves it
// time to exit after them.
const stopTimeout = 15 * time.Second

// Time the processes left in the cgroup of a server get to exit once killed.
const killTimeout = 10 * time.Second

// Description of errors from starting a server.
const descStartServer = "cannot start the server of a worker's socket"

// One run of the program that serves a socket.
type process struct {
	cmd     *exec.Cmd     // Server process.
	conn    *control.Conn // The agent's end of the control connection to the server.
	started time.Time     // When the process started.
	exited  chan struct{} // Closed once the process has exited.
	err     error         // Why the process exited; set before exited is closed.
}

// Starts the program of the opener in the cgroup of the server, and sends it
// the worker of s over a new control connection.
//
// The process is killed once the server's end of the control connection closes,
// since a server that closes it while it runs no longer follows the agent.
func (s *Socket) startProcess() (*process, error) {
	ours, theirs, err := newConn(s.assigned)
	if err != nil {
		return nil, err
	}
	cmd, err := s.spawn(theirs)
	_ = theirs.Close()
	if err != nil {
		_ = ours.Close()
		return nil, err
	}
	p := &process{
		cmd:     cmd,
		conn:    ours,
		started: time.Now(),
		exited:  make(chan struct{}),
	}
	go func() {
		p.err = crex.Catch(cmd.Wait)
		close(p.exited)
	}()
	go p.killOnClose()
	return p, nil
}

// Kills the process once the server's end of the control connection closes or
// sends a message, which the agent never asks of it. Returns without killing
// it when the agent's end is closed first.
func (p *process) killOnClose() {
	if err := p.conn.AwaitClose(); errors.Is(err, net.ErrClosed) {
		return
	}
	// Kill signals through the pidfd of the process, which cannot reach another process.
	_ = p.cmd.Process.Kill()
}

// Returns the two ends of a new control connection to a server, with a sent
// over it.
func newConn(a control.Assignment) (*control.Conn, *control.Conn, error) {
	ours, theirs, err := control.Pair()
	if err != nil {
		return nil, nil, crex.From(err).
			Description(descStartServer).
			Err()
	}
	if err := ours.SendAssignment(a); err != nil {
		_ = ours.Close()
		_ = theirs.Close()
		return nil, nil, crex.From(err).
			Description(descStartServer).
			Err()
	}
	return ours, theirs, nil
}

// Starts the program of the opener in the cgroup of the server, as the user
// and group of the server, with copies of the listening socket, of ctl, and
// of a new socket connected to journald.
func (s *Socket) spawn(ctl *control.Conn) (*exec.Cmd, error) {
	files, err := s.serverFiles(ctl)
	if err != nil {
		return nil, err
	}
	defer closeFiles(files)
	if err := cgroup.Create(s.serverCgroup); err != nil {
		return nil, crex.From(err).
			Description(descStartServer).
			Err()
	}
	program := s.opener.program
	cmd := &exec.Cmd{
		Path:        program,
		Args:        append([]string{program}, s.opener.args...),
		Env:         []string{},
		Dir:         "/",
		Stderr:      os.Stderr,
		ExtraFiles:  files,
		SysProcAttr: serverAttr(s.id),
	}
	if err := cgroup.Start(cmd, s.serverCgroup); err != nil {
		_ = cgroup.Remove(s.serverCgroup)
		return nil, crex.From(err).
			Description(descStartServer).
			Err()
	}
	return cmd, nil
}

// Returns copies of the listening socket, of ctl, and of a new socket
// connected to journald, which the server finds as [control.ListenerFD],
// [control.ConnFD], and [control.JournalFD].
func (s *Socket) serverFiles(ctl *control.Conn) ([]*os.File, error) {
	listener, err := s.listener.File()
	if err != nil {
		return nil, crex.From(crex.Explain(err)).
			Description(descStartServer).
			Err()
	}
	end, err := ctl.File()
	if err != nil {
		_ = listener.Close()
		return nil, crex.From(err).
			Description(descStartServer).
			Err()
	}
	journal, err := s.opener.dialJournal()
	if err != nil {
		closeFiles([]*os.File{listener, end})
		return nil, err
	}
	return []*os.File{listener, end, journal}, nil
}

// Closes files, which a started process holds copies of.
func closeFiles(files []*os.File) {
	for _, f := range files {
		_ = f.Close()
	}
}

// Starts the server again each time it exits on its own, until ctx ends, then
// closes s.supervised.
//
// The delay before each start comes from delays, fed with how long the server
// stayed started. A supervisor that panics stops, and the failure is logged.
func (s *Socket) supervise(ctx context.Context, delays *retry.Backoff) {
	defer close(s.supervised)
	err := crex.Catch(func() error {
		for {
			ran, ok := s.awaitProcessExit(ctx)
			if !ok || !retry.Sleep(ctx, delays.Next(ran)) {
				return nil
			}
			p, err := s.startProcess()
			if err != nil {
				crex.LogError(s.logger, crex.From(err).
					Recovery("cruxd starts the server again after the next delay. If it keeps failing, check the cruxw program.").
					Err())
				continue
			}
			s.process = p
		}
	})
	if err != nil {
		crex.LogError(s.logger, crex.From(err).
			Description("cannot supervise the server of a worker's socket").
			Recovery("Stop and start the blueprint to start the server again.").
			Err())
	}
}

// Waits for the server process to exit, logs the exit, closes its control
// connection, and kills whatever it left in its cgroup.
//
// Returns how long the process ran, or zero when none runs, and false when
// ctx ends first.
func (s *Socket) awaitProcessExit(ctx context.Context) (time.Duration, bool) {
	if s.process == nil {
		return 0, true
	}
	select {
	case <-ctx.Done():
		return 0, false
	case <-s.process.exited:
	}
	ran := time.Since(s.process.started)
	b := crex.From(s.process.err)
	if s.process.err == nil {
		b = crex.Fail(nil).
			Reason("the server exited while its control connection was open").
			Blame(crex.BlameDeveloper)
	}
	crex.LogError(s.logger, b.
		Description("the server of a worker's socket exited").
		Recovery("cruxd starts the server again after a delay.").
		Err())
	_ = s.process.conn.Close()
	s.process = nil
	if err := killLeftovers(ctx, s.serverCgroup); err != nil {
		crex.LogError(s.logger, crex.From(err).
			Description("cannot kill what the server of a worker's socket left").
			Recovery("cruxd starts the server again after a delay, and kills what is left again first.").
			Err())
	}
	return ran, true
}

// Asks the server process to stop (SIGTERM), and kills it when it has not
// exited within [stopTimeout]. Returns once it has exited.
func (p *process) stop() error {
	if err := p.cmd.Process.Signal(syscall.SIGTERM); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return crex.From(err).
			Reason("the server could not be asked to stop").
			Err()
	}
	t := time.NewTimer(stopTimeout)
	defer t.Stop()
	select {
	case <-p.exited:
		return nil
	case <-t.C:
	}
	if err := p.cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return crex.From(err).
			Reason("the server could not be killed").
			Err()
	}
	<-p.exited
	return nil
}
