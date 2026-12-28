package supervisor

import (
	"context"
	"errors"
	"io"
	"log/slog"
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
	minRestartDelay = time.Second // Delay before the second start of a server that keeps exiting; the first is immediate.
	maxRestartDelay = time.Minute // Longest delay before starting a server again.
	restartReset    = time.Minute // Time a server keeps running after which the delay starts over.
)

// Time a server gets to exit once asked to stop, after which it is killed.
// cruxw gives the requests in progress 10 seconds to finish, so this leaves it
// time to exit after them.
const stopTimeout = 15 * time.Second

// Time the processes left in a server's cgroup get to exit once killed.
const killTimeout = 10 * time.Second

// Description of errors from starting a server.
const descStartServer = "cannot start a worker's server"

// One run of the program that serves a socket.
type process struct {
	cmd     *exec.Cmd     // Server process.
	conn    *control.Conn // The agent's end of the control connection to the server.
	started time.Time     // When the process started.
	exited  chan struct{} // Closed once the process has exited.
	err     error         // Why the process exited; set before exited is closed.
}

// Starts the server program in its cgroup, and tells it which worker it
// serves over a new control connection.
//
// Reports the server sends back are handed to the socket's report handler. If
// the server closes its end of the connection, or sends anything that is not a
// report, it is killed, since it is no longer behaving as the agent expects.
// Records about the server carry ctx's log attributes.
func (s *Socket) startProcess(ctx context.Context) (*process, error) {
	ours, theirs, err := openConn(s.assigned)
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
	go p.receiveReports(ctx, s.onReport)
	slog.DebugContext(ctx, "worker's server started",
		"pid", cmd.Process.Pid,
		"cgroup", s.serverCgroup,
	)
	return p, nil
}

// Reads the server's reports and hands each one to onReport.
//
// When the server closes its end of the connection, or sends something that is
// not a report, the server is killed. A message that is not a report is also
// logged, since it points to a bug in the server. When the agent closes its own
// end first, the server is being stopped on purpose, so it is left alone.
// Records carry ctx's log attributes.
func (p *process) receiveReports(ctx context.Context, onReport func(control.Report)) {
	for {
		r, err := p.conn.ReceiveReport()
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			if !errors.Is(err, io.EOF) {
				crex.LogError(ctx, err)
			}
			break
		}
		slog.DebugContext(ctx, "report received from the worker",
			"cgroup", r.Cgroup,
			"readiness", r.Readiness.State,
		)
		onReport(r)
	}
	// Kill signals through the process's pidfd, which cannot reach another process.
	_ = p.cmd.Process.Kill()
}

// Returns the two ends of a new control connection to a server, with a sent
// over it.
func openConn(a control.Assignment) (*control.Conn, *control.Conn, error) {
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

// Starts the connector's program in the server's cgroup, as the user and group of
// the server, with copies of the listening socket, of ctl, and of a new socket
// connected to journald.
func (s *Socket) spawn(ctl *control.Conn) (*exec.Cmd, error) {
	files, err := s.serverFiles(ctl)
	if err != nil {
		return nil, err
	}
	defer closeAllFiles(files)
	if err := cgroup.Create(s.serverCgroup); err != nil {
		return nil, crex.From(err).
			Description(descStartServer).
			Err()
	}
	program := s.connector.program
	cmd := &exec.Cmd{
		Path:        program,
		Args:        append([]string{program}, s.connector.args...),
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
	journal, err := s.connector.dialJournal()
	if err != nil {
		closeAllFiles([]*os.File{listener, end})
		return nil, err
	}
	return []*os.File{listener, end, journal}, nil
}

// Closes files, which a running process holds copies of.
func closeAllFiles(files []*os.File) {
	for _, f := range files {
		_ = f.Close()
	}
}

// Starts the server again each time it exits on its own, until ctx ends, then
// closes s.supervised.
//
// The delay before each start comes from delays, fed with how long the server
// kept running. A supervisor that panics stops, and the failure is logged.
func (s *Socket) supervise(ctx context.Context, delays *retry.Backoff) {
	defer close(s.supervised)
	err := crex.Catch(func() error {
		for {
			ran, ok := s.awaitProcessExit(ctx)
			if !ok || !retry.Sleep(ctx, delays.Next(ran)) {
				return nil
			}
			p, err := s.startProcess(ctx)
			if err != nil {
				crex.LogError(ctx, crex.From(err).
					Description("cannot start a worker's server again").
					Err())
				continue
			}
			s.process = p
		}
	})
	if err != nil {
		crex.LogError(ctx, crex.From(err).
			Description("cannot supervise a worker's server").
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
	crex.LogError(ctx, b.
		Description("worker's server exited").
		Err())
	_ = s.process.conn.Close()
	s.process = nil
	if err := killLeftovers(ctx, s.serverCgroup); err != nil {
		crex.LogError(ctx, crex.From(err).
			Description("cannot kill what a worker's server left behind").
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
