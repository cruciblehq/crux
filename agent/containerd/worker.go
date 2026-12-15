package containerd

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/opencontainers/runtime-spec/specs-go"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest"
	"github.com/cruciblehq/crux/retry"
	"github.com/cruciblehq/crux/worker/supervisor"
)

// Restart delays of a worker that exits.
const (
	minRestartDelay = time.Second // Delay before restarting a worker that exits for the first time.
	maxRestartDelay = time.Minute // Longest delay before restarting a worker.
	restartReset    = time.Minute // Time a worker stays started after which the delay starts over.
)

// One worker of a replica and the container it currently runs in.
//
// The worker has a cgroup of its own, under the cgroup of its slice, which
// outlives its containers: each container gets a cgroup below it, and so does
// the server of the worker's socket. ctr, socket, started, and
// delays belong to whoever starts and stops the worker: the supervisor while it
// runs, and the caller that starts or stops the blueprint otherwise. mu
// protects running and restarts, which are read from outside.
type worker struct {
	desc     manifest.Worker    // Worker as the description gives it.
	opts     agent.ExecOptions  // Container spec and environment of the main process.
	cgroup   string             // Cgroup path of the worker, relative to the cgroup root.
	delays   *retry.Backoff     // Delays before restarts.
	ctr      *container         // Container the worker runs in; nil when it has none.
	socket   *supervisor.Socket // Socket through which the worker talks to the agent; nil until the worker first starts.
	started  time.Time          // When the current container started.
	mu       sync.Mutex         // Protects running and restarts.
	running  bool               // Whether the worker's main process is running.
	restarts int                // Times the worker was restarted since the blueprint started.
}

// Starts each worker of b, with no restarts counted, and stops at the first
// that fails to start.
func (a *Agent) startWorkers(ctx context.Context, b *blueprint) error {
	for _, rp := range b.replicas {
		for _, w := range rp.workers {
			w.mu.Lock()
			w.restarts = 0
			w.mu.Unlock()
			if err := a.startWorker(ctx, b, rp, w); err != nil {
				return err
			}
		}
	}
	return nil
}

// Starts w in a fresh container, in a cgroup below the cgroup of w.
//
// The container gets the socket of w, which is opened when w first starts.
// Workers use the network of the instance.
func (a *Agent) startWorker(ctx context.Context, b *blueprint, rp *replica, w *worker) error {
	if err := a.openSocket(b, rp, w); err != nil {
		return atWorker(crex.Wrapf(ErrBlueprint, err, "the socket of the worker could not be opened"), rp.desc, w.desc)
	}
	mounts := []specs.Mount{w.socket.Mount()}
	ctr, err := a.createContainer(ctx, b.namespace, w.cgroup, b.images[rp.desc.Service], w.desc.Spec.OCI, w.opts, mounts)
	if err != nil {
		return atWorker(crex.Wrapf(ErrBlueprint, err, "the container of the worker could not be created"), rp.desc, w.desc)
	}
	if err := ctr.start(ctx); err != nil {
		_ = ctr.remove(context.WithoutCancel(ctx))
		return atWorker(crex.Wrapf(ErrBlueprint, err, "the container of the worker could not be started"), rp.desc, w.desc)
	}
	w.ctr = ctr
	w.started = time.Now()
	w.mu.Lock()
	w.running = true
	w.mu.Unlock()
	return nil
}

// Opens the socket of w, unless w has one.
func (a *Agent) openSocket(b *blueprint, rp *replica, w *worker) error {
	if w.socket != nil {
		return nil
	}
	s, err := a.sockets.Open(b.id, rp.desc, w.desc, w.cgroup)
	if err != nil {
		return err
	}
	w.socket = s
	return nil
}

// Closes the socket of w, if it has one.
func closeSocket(w *worker) error {
	if w.socket == nil {
		return nil
	}
	err := w.socket.Close()
	w.socket = nil
	return err
}

// Closes the sockets of the workers of b, logging the sockets that fail to
// close, since the agent is closing.
func closeSockets(b *blueprint) {
	for _, rp := range b.replicas {
		for _, w := range rp.workers {
			if err := closeSocket(w); err != nil {
				logFailure("cannot close the socket of a worker", "cruxd removes what the socket left the next time it starts.", atWorker(err, rp.desc, w.desc), "blueprint", b.id)
			}
		}
	}
}

// Stops the container of w, if it has one, and removes it.
func (a *Agent) discardWorker(ctx context.Context, w *worker) error {
	if w.ctr == nil {
		return nil
	}
	w.mu.Lock()
	w.running = false
	w.mu.Unlock()
	if err := w.ctr.stop(ctx); err != nil && !errors.Is(err, agent.ErrContainerNotStarted) {
		return err
	}
	err := w.ctr.remove(ctx)
	w.ctr = nil
	return err
}

// Starts supervising each worker of b under ctx.
//
// A supervisor that panics stops, and the failure is logged.
func (a *Agent) supervise(ctx context.Context, b *blueprint) {
	for _, rp := range b.replicas {
		for _, w := range rp.workers {
			b.done.Go(func() {
				err := crex.Catch(func() error {
					a.superviseWorker(ctx, b, rp, w)
					return nil
				})
				if err != nil {
					logFailure("cannot supervise a worker", "Stop and start the blueprint to supervise its workers again.", atWorker(err, rp.desc, w.desc), "blueprint", b.id)
				}
			})
		}
	}
}

// Starts w again in a fresh container each time it exits, until ctx ends.
//
// The delay before each restart comes from the worker's backoff, fed with how
// long the worker stayed started. A worker without a container, because it
// failed to start, is started after the next delay. The last container is
// left to whoever ended the context.
func (a *Agent) superviseWorker(ctx context.Context, b *blueprint, rp *replica, w *worker) {
	for {
		ran, ok := a.awaitWorkerExit(ctx, b, rp, w)
		if !ok || !retry.Sleep(ctx, w.delays.Next(ran)) {
			return
		}
		if err := a.startWorker(ctx, b, rp, w); err != nil {
			logFailure("cannot start a worker again", "cruxd starts the worker again after the next delay. If it keeps failing, check the service image and that containerd is running.", err, "blueprint", b.id)
			continue
		}
		w.mu.Lock()
		w.restarts++
		w.mu.Unlock()
	}
}

// Waits for the container of w to exit, then removes it.
//
// Returns how long the container ran, or zero when w has no container, and
// false when ctx ends first. A container that cannot be removed is logged.
func (a *Agent) awaitWorkerExit(ctx context.Context, b *blueprint, rp *replica, w *worker) (time.Duration, bool) {
	if w.ctr == nil {
		return 0, true
	}
	select {
	case <-ctx.Done():
		return 0, false
	case <-w.ctr.exitCh:
	}
	ran := time.Since(w.started)
	if err := a.discardWorker(context.WithoutCancel(ctx), w); err != nil {
		logFailure("cannot remove the container of an exited worker", "Check that containerd is running.", atWorker(err, rp.desc, w.desc), "blueprint", b.id)
	}
	return ran, true
}

// Stops supervising b, then stops and removes the containers of its workers,
// closes their sockets, and removes its cgroups.
//
// Cleanup goes on when ctx ends.
func (a *Agent) stopWorkers(ctx context.Context, b *blueprint) error {
	b.cancel()
	b.done.Wait()
	ctx = context.WithoutCancel(ctx)
	for _, rp := range b.replicas {
		for _, w := range rp.workers {
			if err := a.discardWorker(ctx, w); err != nil {
				return atWorker(err, rp.desc, w.desc)
			}
			if err := closeSocket(w); err != nil {
				return atWorker(err, rp.desc, w.desc)
			}
		}
	}
	return removeNamespaceCgroup(b.namespace)
}

// Wraps err, a failure of worker w of replica rp, with where the worker is in
// its blueprint.
func atWorker(err error, rp manifest.Replica, w manifest.Worker) error {
	return crex.AtName(crex.AtName(err, "worker", w.Name), "replica", rp.ID)
}
