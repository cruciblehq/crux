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
	wp "github.com/cruciblehq/crux/worker"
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
// its containers. Each container gets a cgroup below it, and so does the
// worker's server. The agent creates each container's network before the
// container and removes it with the container (dies with it). Most fields belong
// to whoever starts and stops the worker: its supervisor while the blueprint
// runs, and otherwise the request that starts or stops the blueprint. A few are
// read and written from elsewhere too, so mu guards them. The firewall reads
// the network and whether the worker is ready, and the worker's socket reports
// when it becomes ready or stops being ready.
type worker struct {
	desc      bundle.Worker      // Worker as the description gives it.
	opts      agent.ExecOptions  // How the worker's containers start: their specification and the main process's environment.
	cgroup    string             // The worker's cgroup path, relative to the cgroup root.
	delays    *retry.Backoff     // Delays before restarts.
	ctr       *container         // Container the worker runs in; nil when it has none.
	network   network            // Network of ctr's run; zero when the worker has no container.
	socket    *supervisor.Socket // Socket through which the worker talks to the agent; nil until the worker first starts.
	ids       idBlock            // Block of IDs of the worker's containers and of its socket's server, held while socket is open.
	started   time.Time          // When the current container started.
	mu        sync.Mutex         // Protects running, restarts, network, container, and readiness.
	running   bool               // Whether the worker's main process is running.
	restarts  int                // Times the worker was restarted since the blueprint started.
	container string             // Container's cgroup the worker runs in now; empty when it has none.
	readiness wp.ReadinessState  // What that container last reported about serving.
}

// Starts each of the blueprint's workers, with no restarts counted, and stops
// at the first that fails to start.
func (a *Agent) startAllWorkers(ctx context.Context, b *blueprint) error {
	for _, rp := range b.replicas {
		for _, w := range rp.workers {
			w.mu.Lock()
			w.restarts = 0
			w.mu.Unlock()
			if err := a.startWorker(withWorkerLogAttrs(ctx, rp, w), b, rp, w); err != nil {
				return err
			}
		}
	}
	return nil
}

// Returns ctx with log attributes that name the worker, its replica, and its
// service.
//
// The blueprint is not among them, since a context about a worker comes from
// one about its blueprint, which names it already.
func withWorkerLogAttrs(ctx context.Context, rp *replica, w *worker) context.Context {
	return crex.WithLogAttrs(ctx,
		"service", rp.desc.Service,
		"replica", rp.desc.ID,
		"worker", w.desc.Name,
	)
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
	n, err := a.createWorkerNetwork(ctx, b.subnet)
	if err != nil {
		return atWorker(crex.Wrap(ErrBlueprint, err), rp.desc, w.desc)
	}
	ctr, err := a.runWorker(ctx, b, rp, w, n.netns)
	if err != nil {
		// A network left behind is removed when the agent next opens.
		_ = a.removeNetwork(ctx, n)
		return err
	}
	w.setRunning(ctr, n)
	slog.DebugContext(ctx, "worker started",
		"link", n.link,
		"addresses", n.addrs,
	)
	return nil
}

// Creates a worker container's network, with an address in subnet.
//
// The network starts from the baseline, which allows nothing
// ([Agent.createNetwork]), and gets the relaxations every worker
// container's network gets ([relaxNetworkToRun]). Nothing is left
// when creating fails.
func (a *Agent) createWorkerNetwork(ctx context.Context, subnet netip.Prefix) (network, error) {
	n, err := a.createNetwork(ctx, subnet)
	if err != nil {
		return network{}, err
	}
	if err := relaxNetworkToRun(n.netns); err != nil {
		// A network left behind is removed when the agent next opens.
		_ = a.removeNetwork(ctx, n)
		return network{}, err
	}
	return n, nil
}

// Notes that the worker now runs in the given container, with the given network.
func (w *worker) setRunning(ctr *container, n network) {
	w.ctr = ctr
	w.started = time.Now()
	w.mu.Lock()
	defer w.mu.Unlock()
	w.network = n
	w.running = true
}

// Returns the network of the container the worker runs in now, and whether
// that container has reported that it can serve. The network is empty when
// the worker has no container.
func (w *worker) currentNetwork() (network, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.network, w.readiness == wp.ReadinessReady
}

// Notes which cgroup the worker's container runs in, so reports from it can
// be told apart from reports by earlier containers.
//
// A new container hasn't reported anything yet, so the worker is not ready.
// An empty cgroup means the worker has no container.
func (w *worker) setContainerCgroup(cg string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.container = cg
	w.readiness = wp.ReadinessStarting
}

// Handles a report that came in through the worker's socket.
//
// A report from the container the worker runs in now says what the worker says
// about serving. A report from an earlier container, sent just before it exited,
// is ignored. Returns the worker's readiness afterwards, and whether the report
// changed it.
func (w *worker) applyReport(r control.Report) (wp.ReadinessState, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.container == "" || r.Cgroup != w.container {
		return w.readiness, false
	}
	changed := w.readiness != r.Readiness.State
	w.readiness = r.Readiness.State
	return w.readiness, changed
}

// Creates and starts a container for the worker, in the network namespace at
// netnsPath.
//
// The worker learns the container's cgroup before the container starts, so a
// report the container sends the moment it starts is not lost.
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

// Opens the worker's socket, unless it already has one.
//
// The socket's server runs as the last ID of a block of IDs the worker holds
// until the socket closes. Reports the worker sends through the socket update
// whether it is ready, and the firewall follows. The socket outlives the
// request that opens it, so the records about its reports name the worker,
// never the request.
func (a *Agent) openSocket(b *blueprint, rp *replica, w *worker) error {
	if w.socket != nil {
		return nil
	}
	ids, err := a.ids.take()
	if err != nil {
		return err
	}
	ctx := withWorkerLogAttrs(b.backgroundContext(), rp, w)
	onReport := func(r control.Report) {
		if readiness, changed := w.applyReport(r); changed {
			slog.InfoContext(ctx, "worker's readiness changed", "readiness", readiness)
			a.updateFirewallAfterChange(ctx)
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

// Closes the worker's socket, if it has one, and returns the worker's block of
// IDs to the pool once the socket is closed.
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

// Closes the blueprint's worker sockets, since the agent is closing.
//
// Sockets that fail to close are logged at debug level, since the agent
// removes what they leave the next time it starts.
func (a *Agent) closeAllSockets(b *blueprint) {
	for _, rp := range b.replicas {
		for _, w := range rp.workers {
			if err := a.closeSocket(w); err != nil {
				logHandledFailure(withWorkerLogAttrs(b.backgroundContext(), rp, w), "cannot close a worker's socket", err)
			}
		}
	}
}

// Stops the worker's container, if it has one, and removes it and its network.
//
// The worker counts as having no network and not being ready from the start,
// so the firewall stops sending it connections before the container goes.
func (a *Agent) discardWorker(ctx context.Context, w *worker) error {
	if w.ctr == nil {
		return nil
	}
	w.mu.Lock()
	n := w.network
	w.network = network{}
	w.running = false
	w.container = ""
	w.readiness = wp.ReadinessStarting
	w.mu.Unlock()
	if err := w.ctr.stop(ctx); err != nil {
		return err
	}
	err := w.ctr.remove(ctx)
	if netErr := a.removeNetwork(ctx, n); netErr != nil {
		err = errors.Join(err, crex.Wrap(ErrBlueprint, netErr))
	}
	w.ctr = nil
	return err
}

// Starts supervising each of the blueprint's workers under ctx.
//
// Each supervisor's records name its worker. A supervisor that panics stops,
// and the failure is logged.
func (a *Agent) supervise(ctx context.Context, b *blueprint) {
	for _, rp := range b.replicas {
		for _, w := range rp.workers {
			ctx := withWorkerLogAttrs(ctx, rp, w)
			b.done.Go(func() {
				err := crex.Catch(func() error {
					a.superviseWorker(ctx, b, rp, w)
					return nil
				})
				if err != nil {
					logFailure(ctx, "cannot supervise a worker", "Stop and start the blueprint to supervise its workers again.", err)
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
		ran, ok := a.awaitWorkerExit(ctx, w)
		if !ok {
			return
		}
		delay := w.delays.Next(ran)
		slog.DebugContext(ctx, "worker will start again", "delay", delay)
		if !retry.Sleep(ctx, delay) {
			return
		}
		if err := a.startWorker(ctx, b, rp, w); err != nil {
			logFailure(ctx, "cannot start a worker again", "", err)
			continue
		}
		w.countRestart()
		a.updateFirewallAfterChange(ctx)
	}
}

// Counts one more restart for the worker.
func (w *worker) countRestart() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.restarts++
}

// Waits for the worker's container to exit, then removes it.
//
// Returns how long the container ran, or zero when w has no container, and
// false when ctx ends first. A container that cannot be removed is logged.
func (a *Agent) awaitWorkerExit(ctx context.Context, w *worker) (time.Duration, bool) {
	if w.ctr == nil {
		return 0, true
	}
	select {
	case <-ctx.Done():
		return 0, false
	case <-w.ctr.exitCh:
	}
	ran := time.Since(w.started)
	slog.DebugContext(ctx, "worker's container exited", "ran", ran)
	if err := a.discardWorker(context.WithoutCancel(ctx), w); err != nil {
		logFailure(ctx, "cannot remove an exited worker's container", "Check that containerd is running.", err)
	}
	a.updateFirewallAfterChange(ctx)
	return ran, true
}

// Stops all of a blueprint's workers and cleans up after them.
//
// Supervision stops first, and the blueprint's endpoints are taken out of the
// firewall. Then each worker's container is stopped and removed, its socket
// closed, and finally the blueprint's subnet is freed and its cgroups removed.
// Cleanup carries on even when ctx ends or the firewall cannot be updated.
func (a *Agent) stopAllWorkers(ctx context.Context, b *blueprint) error {
	b.stopSupervision()
	a.setEndpoints(ctx, b, nil)
	firewallErr := a.updateFirewall(ctx)
	ctx = context.WithoutCancel(ctx)
	for _, rp := range b.replicas {
		for _, w := range rp.workers {
			if err := a.stopWorker(withWorkerLogAttrs(ctx, rp, w), w); err != nil {
				return errors.Join(firewallErr, atWorker(err, rp.desc, w.desc))
			}
		}
	}
	b.subnet = netip.Prefix{}
	return errors.Join(firewallErr, removeNamespaceCgroup(b.namespace))
}

// Stops and removes the worker's container, and closes its socket.
func (a *Agent) stopWorker(ctx context.Context, w *worker) error {
	if err := a.discardWorker(ctx, w); err != nil {
		return err
	}
	if err := a.closeSocket(w); err != nil {
		return err
	}
	slog.DebugContext(ctx, "worker stopped")
	return nil
}

// Wraps err, a failure of worker w of replica rp, with where the worker is in
// its blueprint.
func atWorker(err error, rp bundle.Replica, w bundle.Worker) error {
	return crex.AtName(crex.AtName(err, "worker", w.Name), "replica", rp.ID)
}
