package containerd

import (
	"context"
	"errors"
	"log/slog"
	"net/netip"
	"sync"
	"time"

	"github.com/opencontainers/runtime-spec/specs-go"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest/bundle"
	"github.com/cruciblehq/crux/retry"
	"github.com/cruciblehq/crux/worker/control"
	"github.com/cruciblehq/crux/worker/supervisor"
)

// Restart delays of a worker that exits.
const (
	minRestartDelay = time.Second // Delay before the second restart of a worker that keeps exiting; the first is immediate.
	maxRestartDelay = time.Minute // Longest delay before restarting a worker.
	restartReset    = time.Minute // Time a worker keeps running after which the delay starts over.
)

// One worker of a replica and the container it runs in.
//
// The worker has a cgroup of its own, under its slice's cgroup, which outlives
// its containers. Each container gets a cgroup below it, and so does the server
// of the worker's socket. The agent creates each container's network before the
// container and removes it with the container (dies with it). ctr, network,
// socket, started, and delays belong to whoever starts and stops the worker,
// which is the supervisor while it runs, and the caller that starts or stops
// the blueprint otherwise. mu protects running, restarts, container, and ready,
// which are read and written from outside, the last two by the reports of the
// worker's socket.
type worker struct {
	desc      bundle.Worker      // Worker as the description gives it.
	opts      agent.ExecOptions  // Container specification and environment of the main process.
	cgroup    string             // Cgroup path of the worker, relative to the cgroup root.
	delays    *retry.Backoff     // Delays before restarts.
	ctr       *container         // Container the worker runs in; nil when it has none.
	network   network            // Network of ctr's run; zero when the worker has no container.
	socket    *supervisor.Socket // Socket through which the worker talks to the agent; nil until the worker first starts.
	ids       idBlock            // Block of IDs of the worker's containers and of its socket's server, held while socket is open.
	started   time.Time          // When the current container started.
	mu        sync.Mutex         // Protects running, restarts, container, and ready.
	running   bool               // Whether the worker's main process is running.
	restarts  int                // Times the worker was restarted since the blueprint started.
	container string             // Cgroup of the worker's current container, relative to the cgroup root; empty when the worker has none.
	ready     bool               // Whether the worker's current container reported that it can serve.
}

// Starts each worker of b, with no restarts counted, and stops at the first
// that fails to start.
func (a *Agent) startAllWorkers(ctx context.Context, b *blueprint) error {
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

// Starts w in a new container, in a cgroup below w's cgroup.
//
// The container gets w's socket, which is opened when w first starts, and new
// namespaces of every type, as the baseline sets. runc creates them with the
// container, except the network namespace, which the agent creates first, with
// its link to the instance and an address in b's subnet, and the container
// joins ([Agent.createWorkerNetwork]).
func (a *Agent) startWorker(ctx context.Context, b *blueprint, rp *replica, w *worker) error {
	if err := a.openSocket(b, rp, w); err != nil {
		return atWorker(crex.Wrap(ErrBlueprint, err), rp.desc, w.desc)
	}
	n, err := a.createWorkerNetwork(b.subnet)
	if err != nil {
		return atWorker(crex.Wrap(ErrBlueprint, err), rp.desc, w.desc)
	}
	ctr, err := a.runWorker(ctx, b, rp, w, n.netns)
	if err != nil {
		// A network left behind is removed when the agent next opens.
		_ = a.removeNetwork(n)
		return err
	}
	w.setRunning(ctr, n)
	return nil
}

// Creates a worker container's network, with an address in subnet.
//
// The network starts from the baseline, which allows nothing
// ([Agent.createNetwork]), and gets the relaxations every worker
// container's network gets ([relaxNetworkToRun]). Nothing is left
// when creating fails.
func (a *Agent) createWorkerNetwork(subnet netip.Prefix) (network, error) {
	n, err := a.createNetwork(subnet)
	if err != nil {
		return network{}, err
	}
	if err := relaxNetworkToRun(n.netns); err != nil {
		// A network left behind is removed when the agent next opens.
		_ = a.removeNetwork(n)
		return network{}, err
	}
	return n, nil
}

// Sets container ctr, with network n, as the one worker w runs in from now on.
func (w *worker) setRunning(ctr *container, n network) {
	w.ctr = ctr
	w.network = n
	w.started = time.Now()
	w.mu.Lock()
	defer w.mu.Unlock()
	w.running = true
}

// Sets cgroup cg as the cgroup of worker w's current container, and makes the
// worker not ready.
//
// An empty cg means the worker has no container.
func (w *worker) setContainerCgroup(cg string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.container = cg
	w.ready = false
}

// Applies report r, which one of worker w's containers sent through the
// worker's socket.
//
// A report from the worker's current container sets whether the worker is
// ready. A report from a container that has exited since it sent the report
// changes nothing. Returns whether the worker is ready afterwards, and whether
// the report changed it.
func (w *worker) applyReport(r control.Report) (ready, changed bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.container == "" || r.Cgroup != w.container {
		return w.ready, false
	}
	changed = w.ready != r.Readiness.Ready
	w.ready = r.Readiness.Ready
	return w.ready, changed
}

// Creates and starts a container for w, in the network namespace at netnsPath.
//
// The container becomes the worker's current container before it starts, so
// a report it sends as soon as it starts is applied.
func (a *Agent) runWorker(ctx context.Context, b *blueprint, rp *replica, w *worker, netnsPath string) (*container, error) {
	mounts := []specs.Mount{w.socket.Mount()}
	ctr, err := a.createContainer(ctx, b.namespace, w.cgroup, b.images[rp.desc.Service], w.opts, mounts, w.ids)
	if err != nil {
		return nil, atWorker(crex.Wrap(ErrBlueprint, err), rp.desc, w.desc)
	}
	ctr.netns = netnsPath
	id := newRecordID()
	w.setContainerCgroup(containerCgroup(w.cgroup, id))
	if err := ctr.start(ctx, id); err != nil {
		w.setContainerCgroup("")
		_ = ctr.remove(context.WithoutCancel(ctx))
		return nil, atWorker(crex.Wrap(ErrBlueprint, err), rp.desc, w.desc)
	}
	return ctr, nil
}

// Opens the socket of worker w, unless the worker has one, with a block of IDs
// that the worker holds until the socket closes. The socket's server runs as
// the block's last ID, and each report the worker sends through the socket is
// applied ([worker.applyReport]).
func (a *Agent) openSocket(b *blueprint, rp *replica, w *worker) error {
	if w.socket != nil {
		return nil
	}
	ids, err := a.ids.take()
	if err != nil {
		return err
	}
	onReport := func(r control.Report) {
		if ready, changed := w.applyReport(r); changed {
			slog.Info("worker readiness changed",
				"blueprint", b.id,
				"replica", rp.desc.ID,
				"worker", w.desc.Name,
				"ready", ready,
			)
		}
	}
	s, err := a.sockets.Open(b.id, rp.desc, w.desc, w.cgroup, ids.serverID(), onReport)
	if err != nil {
		a.ids.release(ids)
		return err
	}
	w.socket = s
	w.ids = ids
	return nil
}

// Closes the socket of w, if it has one, and returns w's block of IDs to the
// pool once the socket is closed.
//
// The caller removes w's containers first, or is closing the agent, whose
// pool goes with it. A socket that fails to close may leave its server
// running, so its block is not used again until the agent starts again.
func (a *Agent) closeSocket(w *worker) error {
	if w.socket == nil {
		return nil
	}
	err := w.socket.Close()
	w.socket = nil
	if err == nil {
		a.ids.release(w.ids)
	}
	return err
}

// Closes the sockets of b's workers, since the agent is closing.
//
// Sockets that fail to close are logged at debug level, since the agent
// removes what they leave the next time it starts.
func (a *Agent) closeAllSockets(b *blueprint) {
	for _, rp := range b.replicas {
		for _, w := range rp.workers {
			if err := a.closeSocket(w); err != nil {
				logHandledFailure("cannot close the socket of a worker", atWorker(err, rp.desc, w.desc), "blueprint", b.id)
			}
		}
	}
}

// Stops the container of w, if it has one, and removes it and its network.
func (a *Agent) discardWorker(ctx context.Context, w *worker) error {
	if w.ctr == nil {
		return nil
	}
	w.mu.Lock()
	w.running = false
	w.container = ""
	w.ready = false
	w.mu.Unlock()
	if err := w.ctr.stop(ctx); err != nil {
		return err
	}
	err := w.ctr.remove(ctx)
	if netErr := a.removeNetwork(w.network); netErr != nil {
		err = errors.Join(err, crex.Wrap(ErrBlueprint, netErr))
	}
	w.ctr = nil
	w.network = network{}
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

// Starts w again in a new container each time it exits, until ctx ends.
//
// The delay before each restart comes from the worker's backoff, fed with how
// long the worker kept running. A worker without a container, because it
// failed to start, is started after the next delay. The last container is
// left to whoever ended the context.
func (a *Agent) superviseWorker(ctx context.Context, b *blueprint, rp *replica, w *worker) {
	for {
		ran, ok := a.awaitWorkerExit(ctx, b, rp, w)
		if !ok || !retry.Sleep(ctx, w.delays.Next(ran)) {
			return
		}
		if err := a.startWorker(ctx, b, rp, w); err != nil {
			logFailure("cannot start a worker again", "", err, "blueprint", b.id)
			continue
		}
		w.countRestart()
	}
}

// Counts one more restart of w.
func (w *worker) countRestart() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.restarts++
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

// Stops supervising b, then stops and removes its workers' containers, closes
// their sockets, frees b's subnet, and removes its cgroups.
//
// Cleanup goes on when ctx ends.
func (a *Agent) stopAllWorkers(ctx context.Context, b *blueprint) error {
	b.stopSupervision()
	ctx = context.WithoutCancel(ctx)
	for _, rp := range b.replicas {
		for _, w := range rp.workers {
			if err := a.stopWorker(ctx, w); err != nil {
				return atWorker(err, rp.desc, w.desc)
			}
		}
	}
	b.subnet = netip.Prefix{}
	return removeNamespaceCgroup(b.namespace)
}

// Stops and removes the container of w, and closes its socket.
func (a *Agent) stopWorker(ctx context.Context, w *worker) error {
	if err := a.discardWorker(ctx, w); err != nil {
		return err
	}
	return a.closeSocket(w)
}

// Wraps err, a failure of worker w of replica rp, with where the worker is in
// its blueprint.
func atWorker(err error, rp bundle.Replica, w bundle.Worker) error {
	return crex.AtName(crex.AtName(err, "worker", w.Name), "replica", rp.ID)
}
