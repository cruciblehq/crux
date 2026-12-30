package containerd

import (
	"sync"
	"time"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/companion"
	"github.com/cruciblehq/crux/companion/control"
	"github.com/cruciblehq/crux/companion/supervisor"
	"github.com/cruciblehq/crux/manifest/bundle"
	"github.com/cruciblehq/crux/retry"
)

// A worker as the agent runs it.
//
// The developer describes a worker as a process. The agent gives each worker a
// station, which holds what the agent sets up for it. The station has a cgroup
// of its own, under its slice's cgroup, which outlives the worker's containers.
// Each container gets a cgroup below it, and so does the worker's companion.
// Stations also hold worker's sockets, blocks of IDs, and the containers the
// workers runs in. The agent creates each container's network before creating
// the container and deletes them together. Most fields belong to whoever starts
// and stops the worker, which is its supervisor while the blueprint runs, and
// otherwise the request that starts or stops the blueprint. A few are read and
// written from elsewhere too, so mu guards them. The firewall reads the network
// and whether the worker is ready, and the worker's socket reports when it
// becomes ready or stops being ready.
type station struct {
	desc      bundle.Worker                  // Worker as the description gives it.
	opts      agent.ExecOptions              // How the worker's containers start: their specification and the main process's environment.
	cgroup    string                         // The worker's cgroup path, relative to the cgroup root.
	delays    *retry.Backoff                 // Delays before restarts.
	ctr       *container                     // Container the worker runs in; nil when it has none.
	network   network                        // Network of ctr as the firewall sees it ([Agent.firewallNetwork]); zero when the worker has no container.
	socket    *supervisor.Socket             // Socket through which the worker talks to the agent; nil until the worker first starts.
	ids       idBlock                        // Block of IDs of the worker's containers and of its companion, held while socket is open.
	startedAt time.Time                      // When the current container started.
	mu        sync.Mutex                     // Protects running, restarts, network, container, and readiness.
	running   bool                           // Whether the worker's main process is running.
	restarts  int                            // Times the worker was restarted since the blueprint started.
	container string                         // Container's cgroup the worker runs in now; empty when it has none.
	readiness companion.WorkerReadinessState // What that container last reported about serving.
}

// Notes that the worker now runs in the given container, whose network the
// firewall sees as n.
func (w *station) setRunning(ctr *container, n network) {
	w.ctr = ctr
	w.startedAt = time.Now()
	w.mu.Lock()
	defer w.mu.Unlock()
	w.network = n
	w.running = true
}

// Returns the network of the container the worker runs in now, and whether
// that container has reported that it can serve. The network is empty when
// the worker has no container.
func (w *station) currentNetwork() (network, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.network, w.readiness == companion.WorkerReadinessReady
}

// Notes which cgroup the worker's container runs in, so reports from it can
// be told apart from reports by earlier containers.
//
// A new container hasn't reported anything yet, so the worker is not ready.
// An empty cgroup means the worker has no container.
func (w *station) setContainerCgroup(cg string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.container = cg
	w.readiness = companion.WorkerReadinessStarting
}

// Handles a report that came in through the worker's socket.
//
// A report from the container the worker runs in now says what the worker says
// about serving. A report from an earlier container, sent just before it exited,
// is ignored. Returns the worker's readiness afterwards, and whether the report
// changed it.
func (w *station) applyReport(r control.Report) (companion.WorkerReadinessState, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.container == "" || r.Cgroup != w.container {
		return w.readiness, false
	}
	changed := w.readiness != r.Readiness.State
	w.readiness = r.Readiness.State
	return w.readiness, changed
}

// Counts one more restart for the worker.
func (w *station) countRestart() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.restarts++
}
