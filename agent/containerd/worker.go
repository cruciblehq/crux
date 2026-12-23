package containerd

import (
	"context"
	"crypto/rand"
	"errors"
	"path/filepath"
	"sync"
	"time"

	"github.com/opencontainers/runtime-spec/specs-go"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest/bundle"
	"github.com/cruciblehq/crux/netns"
	"github.com/cruciblehq/crux/retry"
	"github.com/cruciblehq/crux/worker/supervisor"
)

// Restart delays of a worker that exits.
const (
	minRestartDelay = time.Second // Delay before restarting a worker that exits for the first time.
	maxRestartDelay = time.Minute // Longest delay before restarting a worker.
	restartReset    = time.Minute // Time a worker keeps running after which the delay starts over.
)

// Setting of a network namespace, given as a path below /proc/sys, that holds
// the lowest port that takes privilege to listen on.
const unprivilegedPortStart = "net/ipv4/ip_unprivileged_port_start"

// Value of [unprivilegedPortStart] that lets processes listen on every port.
const everyPortUnprivileged = "0"

// One worker of a replica and the container it runs in.
//
// The worker has a cgroup of its own, under its slice's cgroup, which outlives
// its containers: each container gets a cgroup below it, and so does the server
// of the worker's socket. The agent creates each container's network namespace
// before the container and removes it with the container. ctr, netns, socket,
// started, and delays belong to whoever starts and stops the worker: the
// supervisor while it runs, and the caller that starts or stops the blueprint
// otherwise. mu protects running and restarts, which are read from outside.
type worker struct {
	desc     bundle.Worker      // Worker as the description gives it.
	opts     agent.ExecOptions  // Container spec and environment of the main process.
	cgroup   string             // Cgroup path of the worker, relative to the cgroup root.
	delays   *retry.Backoff     // Delays before restarts.
	ctr      *container         // Container the worker runs in; nil when it has none.
	netns    string             // Path of ctr's network namespace; empty when the worker has no container.
	socket   *supervisor.Socket // Socket through which the worker talks to the agent; nil until the worker first starts.
	ids      idBlock            // Block of IDs of the worker's containers and of its socket's server, held while socket is open.
	started  time.Time          // When the current container started.
	mu       sync.Mutex         // Protects running and restarts.
	running  bool               // Whether the worker's main process is running.
	restarts int                // Times the worker was restarted since the blueprint started.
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
// container, except the network namespace, which the agent creates first and
// the container joins, so the agent can set it up before the container runs
// ([createNetns]). Its name is random, so no run of a worker ever finds
// another's namespace.
func (a *Agent) startWorker(ctx context.Context, b *blueprint, rp *replica, w *worker) error {
	if err := a.openSocket(b, rp, w); err != nil {
		return atWorker(crex.Wrapf(ErrBlueprint, err, "the worker's socket could not be opened"), rp.desc, w.desc)
	}
	path := filepath.Join(a.netnsDir, rand.Text())
	if err := createNetns(path); err != nil {
		return atWorker(crex.Wrapf(ErrBlueprint, err, "the worker's network namespace could not be created"), rp.desc, w.desc)
	}
	ctr, err := a.runWorker(ctx, b, rp, w, path)
	if err != nil {
		// RemoveAll removes what is left when the agent starts again.
		_ = netns.Remove(path)
		return err
	}
	w.setRunning(ctr, path)
	return nil
}

// Keeps that w runs in ctr from now, with its network namespace at path.
func (w *worker) setRunning(ctr *container, path string) {
	w.ctr = ctr
	w.netns = path
	w.started = time.Now()
	w.mu.Lock()
	defer w.mu.Unlock()
	w.running = true
}

// Creates a network namespace at path, with the relaxation every container's
// network gets ([bringLoopbackUp]), and every port open to every process
// ([allowEveryPort]).
//
// Nothing is left at path when creating fails.
func createNetns(path string) error {
	if err := netns.Create(path); err != nil {
		return err
	}
	if err := prepareNetns(path); err != nil {
		// RemoveAll removes what is left when the agent starts again.
		_ = netns.Remove(path)
		return err
	}
	return nil
}

// Brings loopback up in the network namespace at path, and opens every port
// in it to every process.
func prepareNetns(path string) error {
	if err := bringLoopbackUp(path); err != nil {
		return err
	}
	return allowEveryPort(path)
}

// Lets every process in the network namespace at path listen on any port.
//
// Ports below 1024 take privilege so that no user can pose as a service of
// the system. The namespace holds one container and nothing else, so there
// is no one to pose as.
func allowEveryPort(path string) error {
	return netns.WriteSysctl(path, unprivilegedPortStart, everyPortUnprivileged)
}

// Creates and starts a container for w, in the network namespace at netnsPath.
func (a *Agent) runWorker(ctx context.Context, b *blueprint, rp *replica, w *worker, netnsPath string) (*container, error) {
	mounts := []specs.Mount{w.socket.Mount()}
	ctr, err := a.createContainer(ctx, b.namespace, w.cgroup, b.images[rp.desc.Service], w.opts, mounts, w.ids)
	if err != nil {
		return nil, atWorker(crex.Wrapf(ErrBlueprint, err, "the worker's container could not be created"), rp.desc, w.desc)
	}
	ctr.netns = netnsPath
	if err := ctr.start(ctx); err != nil {
		_ = ctr.remove(context.WithoutCancel(ctx))
		return nil, atWorker(crex.Wrapf(ErrBlueprint, err, "the worker's container could not be started"), rp.desc, w.desc)
	}
	return ctr, nil
}

// Opens the socket of w, unless w has one, with a block of IDs that w holds
// until the socket closes. The socket's server runs as the block's last ID.
func (a *Agent) openSocket(b *blueprint, rp *replica, w *worker) error {
	if w.socket != nil {
		return nil
	}
	ids, err := a.ids.take()
	if err != nil {
		return err
	}
	s, err := a.sockets.Open(b.id, rp.desc, w.desc, w.cgroup, ids.serverID())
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

// Closes the sockets of b's workers, logging the sockets that fail to close,
// since the agent is closing.
func (a *Agent) closeAllSockets(b *blueprint) {
	for _, rp := range b.replicas {
		for _, w := range rp.workers {
			if err := a.closeSocket(w); err != nil {
				logFailure("cannot close the socket of a worker", "cruxd removes what the socket left the next time it starts.", atWorker(err, rp.desc, w.desc), "blueprint", b.id)
			}
		}
	}
}

// Stops the container of w, if it has one, and removes it and its network
// namespace.
func (a *Agent) discardWorker(ctx context.Context, w *worker) error {
	if w.ctr == nil {
		return nil
	}
	w.mu.Lock()
	w.running = false
	w.mu.Unlock()
	if err := w.ctr.stop(ctx); err != nil && !errors.Is(err, agent.ErrContainerNotRunning) {
		return err
	}
	err := w.ctr.remove(ctx)
	if nsErr := netns.Remove(w.netns); nsErr != nil {
		err = errors.Join(err, crex.Wrap(ErrBlueprint, nsErr))
	}
	w.ctr = nil
	w.netns = ""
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
			logFailure("cannot start a worker again", "cruxd starts the worker again after the next delay. If it keeps failing, check the service image and that containerd is running.", err, "blueprint", b.id)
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
// their sockets, and removes its cgroups.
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
