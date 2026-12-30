package containerd

import (
	"context"
	"log/slog"
	"time"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/retry"
)

// Restart delays of a worker that exits.
const (
	minRestartDelay = time.Second // Delay before the second restart of a worker that keeps exiting; the first is immediate.
	maxRestartDelay = time.Minute // Longest delay before restarting a worker.
	restartReset    = time.Minute // Time a worker keeps running after which the delay starts over.
)

// Returns the backoff that each worker's restarts start from.
func newRestartBackoff() (*retry.Backoff, error) {
	strategy, err := retry.NewExponential(minRestartDelay, 2, maxRestartDelay)
	if err != nil {
		return nil, crex.From(err).
			Blame(crex.BlameDeveloper).
			Err()
	}
	restarts, err := retry.NewBackoff(strategy, restartReset)
	if err != nil {
		return nil, crex.From(err).
			Blame(crex.BlameDeveloper).
			Err()
	}
	return restarts, nil
}

// Starts supervising each of the blueprint's workers under ctx.
//
// Each supervisor's records name its worker. A supervisor that panics stops,
// and the failure is logged.
func (a *Agent) supervise(ctx context.Context, b *blueprint) {
	for _, pl := range b.allWorkers() {
		ctx := pl.withLogAttrs(ctx)
		b.done.Go(func() {
			err := crex.Catch(func() error {
				a.superviseWorker(ctx, pl)
				return nil
			})
			if err != nil {
				logFailure(ctx, "failed to supervise a worker", "Stop and start the blueprint to supervise its workers again.", err)
			}
		})
	}
}

// Starts the worker again in a new container each time it exits, until ctx ends.
//
// The delay before each restart comes from the worker's backoff, fed with how
// long the worker kept running. A worker without a container, because it
// failed to start, is started after the next delay. The last container is
// left to whoever ended the context.
func (a *Agent) superviseWorker(ctx context.Context, pl placement) {
	w := pl.w
	for {
		ran, ok := a.awaitWorkerExit(ctx, w)
		if !ok {
			return
		}
		delay := w.delays.Next(ran)
		slog.DebugContext(ctx, "worker will start again", "delay", delay)
		if !retry.Sleep(ctx, delay) {
			return
		}
		if err := a.startWorker(ctx, pl); err != nil {
			logFailure(ctx, "failed to start a worker again", "", err)
			continue
		}
		w.countRestart()
		a.updateFirewallAfterChange(ctx)
	}
}

// Waits for the worker's container to exit, then deletes it.
//
// Returns how long the container ran, or zero when w has no container, and
// false when ctx ends first. A container that cannot be deleted is logged.
func (a *Agent) awaitWorkerExit(ctx context.Context, w *station) (time.Duration, bool) {
	if w.ctr == nil {
		return 0, true
	}
	select {
	case <-ctx.Done():
		return 0, false
	case <-w.ctr.exitCh:
	}
	ran := time.Since(w.startedAt)
	slog.DebugContext(ctx, "worker's container exited", "ran", ran)
	if err := a.discardWorker(context.WithoutCancel(ctx), w); err != nil {
		logFailure(ctx, "failed to delete an exited worker's container", "Check that containerd is running.", err)
	}
	a.updateFirewallAfterChange(ctx)
	return ran, true
}

// Stops supervising b's workers, and waits until the supervisors have returned.
func (b *blueprint) stopSupervision() {
	if b.cancel != nil {
		b.cancel()
	}
	b.done.Wait()
}

// Stops supervising every blueprint and closes their workers' sockets. The
// caller must hold a.blueprintOps.
func (a *Agent) endSupervision() {
	for _, b := range a.allBlueprints() {
		b.stopSupervision()
		a.closeAllSockets(b)
	}
}
