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
	"github.com/cruciblehq/crux/companion/control"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/retry"
	"github.com/cruciblehq/crux/xos"
)

// Restart delays of a companion that exits on its own.
const (
	minRestartDelay = time.Second // Delay before the second start of a companion that keeps exiting; the first is immediate.
	maxRestartDelay = time.Minute // Longest delay before starting a companion again.
	restartReset    = time.Minute // Time a companion keeps running after which the delay starts over.
)

// Time a companion gets to exit once asked to stop, after which it is killed.
// cruxw gives the requests in progress 10 seconds to finish, so this leaves it
// time to exit after them.
const stopTimeout = 15 * time.Second

// Time the processes left in a companion's cgroup get to exit once killed.
const killTimeout = 10 * time.Second

// Description of errors from starting a companion.
const descStartCompanion = "failed to start a worker's companion"

// One run of the program that serves a socket.
type process struct {
	cmd       *exec.Cmd     // Companion process.
	conn      *control.Conn // The agent's end of the control connection to the companion.
	startedAt time.Time     // When the process started.
	exited    chan struct{} // Closed once the process has exited.
	err       error         // Why the process exited; set before exited is closed.
}

// Starts the companion program in its cgroup, and tells it over a new control
// connection which worker it serves, and the worker's names with the sockets
// to answer them on, if the worker has any yet.
//
// Reports the companion sends back are handed to the socket's report handler.
// If the companion closes its end of the connection, or sends anything that is
// not a report, it is killed, since it is no longer behaving as the agent
// expects. Records about the companion carry ctx's log attributes. The caller
// holds s.mu.
func (s *Socket) startProcess(ctx context.Context) (*process, error) {
	ours, theirs, err := openConn(s.assigned)
	if err != nil {
		return nil, err
	}
	if s.packet != nil {
		if err := ours.SendNames(s.names, s.packet, s.stream); err != nil {
			_ = ours.Close()
			_ = theirs.Close()
			return nil, crex.From(err).
				Description(descStartCompanion).
				Err()
		}
	}
	cmd, err := s.spawn(theirs)
	_ = theirs.Close()
	if err != nil {
		_ = ours.Close()
		return nil, err
	}
	p := &process{
		cmd:       cmd,
		conn:      ours,
		startedAt: time.Now(),
		exited:    make(chan struct{}),
	}
	go func() {
		p.err = crex.Catch(cmd.Wait)
		close(p.exited)
	}()
	go p.receiveReports(ctx, s.onReport)
	slog.DebugContext(ctx, "worker's companion started",
		"pid", cmd.Process.Pid,
		"cgroup", s.companionCgroup,
	)
	return p, nil
}

// Reads the companion's reports and hands each one to onReport.
//
// When the companion closes its end of the connection, or sends something that
// is not a report, the companion is killed. A message that is not a report is
// also logged, since it points to a bug in the companion. When the agent closes
// its own end first, the companion is being stopped on purpose, so it is left
// alone. Records carry ctx's log attributes.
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

// Returns the two ends of a new control connection to a companion, with a sent
// over it.
func openConn(a control.Assignment) (*control.Conn, *control.Conn, error) {
	ours, theirs, err := control.Pair()
	if err != nil {
		return nil, nil, crex.From(err).
			Description(descStartCompanion).
			Err()
	}
	if err := ours.SendAssignment(a); err != nil {
		_ = ours.Close()
		_ = theirs.Close()
		return nil, nil, crex.From(err).
			Description(descStartCompanion).
			Err()
	}
	return ours, theirs, nil
}

// Starts the connector's program in the companion's cgroup, as the user and
// group of the companion, with copies of the listening socket, of ctl, and
// of a new socket connected to journald.
func (s *Socket) spawn(ctl *control.Conn) (*exec.Cmd, error) {
	files, err := s.companionFiles(ctl)
	if err != nil {
		return nil, err
	}
	defer xos.CloseAll(files)
	if err := cgroup.Create(s.companionCgroup); err != nil {
		return nil, crex.From(err).
			Description(descStartCompanion).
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
		SysProcAttr: companionAttr(s.id),
	}
	if err := cgroup.Start(cmd, s.companionCgroup); err != nil {
		_ = cgroup.Delete(s.companionCgroup)
		return nil, crex.From(err).
			Description(descStartCompanion).
			Err()
	}
	return cmd, nil
}

// Returns copies of the listening socket, of ctl, and of a new socket
// connected to journald, which the companion finds as [control.ListenerFD],
// [control.ConnFD], and [control.JournalFD].
func (s *Socket) companionFiles(ctl *control.Conn) ([]*os.File, error) {
	listener, err := s.listener.File()
	if err != nil {
		return nil, crex.From(crex.Explain(err)).
			Description(descStartCompanion).
			Err()
	}
	end, err := ctl.File()
	if err != nil {
		_ = listener.Close()
		return nil, crex.From(err).
			Description(descStartCompanion).
			Err()
	}
	journal, err := s.connector.dialJournal()
	if err != nil {
		xos.CloseAll([]*os.File{listener, end})
		return nil, err
	}
	return []*os.File{listener, end, journal}, nil
}

// Starts the companion again each time it exits on its own, until ctx ends, then
// closes s.supervised.
//
// The delay before each start comes from delays, fed with how long the companion
// kept running. A supervisor that panics stops, and the failure is logged.
func (s *Socket) supervise(ctx context.Context, delays *retry.Backoff) {
	defer close(s.supervised)
	err := crex.Catch(func() error {
		for {
			ran, ok := s.awaitProcessExit(ctx)
			if !ok || !retry.Sleep(ctx, delays.Next(ran)) {
				return nil
			}
			s.mu.Lock()
			p, err := s.startProcess(ctx)
			s.process = p
			s.mu.Unlock()
			if err != nil {
				crex.LogError(ctx, crex.From(err).
					Description("failed to start a worker's companion again").
					Err())
			}
		}
	})
	if err != nil {
		crex.LogError(ctx, crex.From(err).
			Description("failed to supervise a worker's companion").
			Recovery("Stop and start the blueprint to start the companion again.").
			Err())
	}
}

// Waits for the companion process to exit, logs the exit, closes its control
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
	ran := time.Since(s.process.startedAt)
	b := crex.From(s.process.err)
	if s.process.err == nil {
		b = crex.Fail(nil).
			Reason("the companion exited while its control connection was open").
			Blame(crex.BlameDeveloper)
	}
	crex.LogError(ctx, b.
		Description("worker's companion exited").
		Err())
	s.mu.Lock()
	_ = s.process.conn.Close()
	s.process = nil
	s.mu.Unlock()
	if err := killLeftovers(ctx, s.companionCgroup); err != nil {
		crex.LogError(ctx, crex.From(err).
			Description("failed to kill what a worker's companion left behind").
			Err())
	}
	return ran, true
}

// Asks the companion process to stop (SIGTERM), and kills it when it has not
// exited within [stopTimeout]. Returns once it has exited.
func (p *process) stop() error {
	if err := p.cmd.Process.Signal(syscall.SIGTERM); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return crex.From(err).
			Reason("the companion could not be asked to stop").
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
			Reason("the companion could not be killed").
			Err()
	}
	<-p.exited
	return nil
}
