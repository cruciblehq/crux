package containerd

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	containerd "github.com/containerd/containerd/v2/client"
	"github.com/containerd/errdefs"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest"
	"github.com/cruciblehq/crux/registry/cache"
	"github.com/cruciblehq/crux/retry"
	"github.com/cruciblehq/crux/worker/supervisor"
	"github.com/cruciblehq/crux/xos"
)

// Default containerd socket and namespace on the instance.
const (
	DefaultSocket    = "/run/containerd/containerd.sock" // Containerd socket on the instance.
	DefaultNamespace = "crux"                            // Containerd namespace for all agent operations.
)

// Containerd configuration.
const (
	runcV2Runtime        = "io.containerd.runc.v2" // OCI runtime used for containers.
	connectTimeout       = 10 * time.Second        // Timeout for establishing the initial containerd gRPC connection.
	healthTimeout        = 5 * time.Second         // Timeout for one containerd health check.
	overlayfsSnapshotter = "overlayfs"             // Snapshotter used for all container and image operations.
)

// Subdirectories of the state directory of the agent.
const (
	blueprintDirName = "blueprints" // Record of each blueprint.
	cacheDirName     = "cache"      // Archives of pulled services.
)

// Compile-time check that Agent implements the agent interface of package agent.
var _ agent.Agent = (*Agent)(nil)

// The agent, implemented on containerd.
//
// An Agent works within the agent's containerd namespace, which holds the
// agent's image store and the containers created with [Agent.CreateContainer].
// Every such image and container belongs to a lease ([Agent.CreateLease]).
// The Agent keeps leases and containers in memory by their identity. Each
// blueprint lives in a namespace of its own (see [Agent.blueprintNamespace]).
// An Agent is opened with [New] and must be closed when no longer needed. It
// keeps its own containerd connection. After [Agent.Close], every method fails
// with an error wrapping [agent.ErrClosed].
type Agent struct {
	conn           *containerd.Client                  // Containerd connection.
	namespace      string                              // Containerd namespace for images and the containers created with [Agent.CreateContainer].
	stateDir       string                              // Directory of the agent's own files, which no worker may reach.
	blueprintDir   string                              // Directory holding the record of each blueprint.
	sockets        *supervisor.Opener                  // Opens the socket of each worker.
	cacheDir       string                              // Directory of the archive cache.
	cache          *cache.Cache                        // Archive cache used when pulling services.
	localResources bool                                // Whether services may be local resources.
	restarts       retry.Strategy                      // Delay before each restart of a worker.
	blueprintOps   sync.Mutex                          // Serializes creating, starting, stopping, restoring, and removing blueprints.
	mu             sync.Mutex                          // Protects leases, containers, blueprints, and whether each blueprint is started.
	leases         map[agent.LeaseID]*lease            // Leases created with [Agent.CreateLease].
	containers     map[agent.ContainerID]*container    // Containers created with [Agent.CreateContainer].
	blueprints     map[manifest.BlueprintID]*blueprint // Blueprints on the instance.
	closed         atomic.Bool                         // Whether Close was called.
}

// Connects to the containerd socket at path and returns the agent.
//
// The usual path on the instance is [DefaultSocket]. Images and containers
// live in namespace, and containers use runc v2 as the OCI runtime. stateDir
// is the directory of the agent's own files, which no worker may reach. In it,
// the agent keeps the record of each blueprint so [Agent.Restore] can create
// them again, and the archives of pulled services, each in a subdirectory
// created when missing, reachable only by the current user. sockets opens the
// socket of each worker. The cache is locked until [Agent.Close]. localResources
// says whether services may be local resources; an agent that serves untrusted
// clients refuses them, so no request can make it read its own files. Gives up
// connecting after [connectTimeout] and returns [agent.ErrUnavailable] on failure.
func New(path, namespace, stateDir string, sockets *supervisor.Opener, localResources bool) (*Agent, error) {
	restarts, err := retry.NewExponential(minRestartDelay, 2, maxRestartDelay)
	if err != nil {
		return nil, err
	}
	blueprintDir, cacheDir, err := makeStateDirs(stateDir)
	if err != nil {
		return nil, err
	}
	conn, archives, err := openStores(path, namespace, cacheDir)
	if err != nil {
		return nil, err
	}
	return &Agent{
		conn:           conn,
		namespace:      namespace,
		stateDir:       stateDir,
		blueprintDir:   blueprintDir,
		sockets:        sockets,
		cacheDir:       cacheDir,
		cache:          archives,
		localResources: localResources,
		restarts:       restarts,
		leases:         make(map[agent.LeaseID]*lease),
		containers:     make(map[agent.ContainerID]*container),
		blueprints:     make(map[manifest.BlueprintID]*blueprint),
	}, nil
}

// Creates the directories of stateDir that hold the blueprint records and
// the archive cache, reachable only by the current user, and returns them.
func makeStateDirs(stateDir string) (string, string, error) {
	blueprintDir := filepath.Join(stateDir, blueprintDirName)
	if err := os.MkdirAll(blueprintDir, xos.OwnerDirMode); err != nil {
		return "", "", crex.Wrap(ErrBlueprint, err)
	}
	cacheDir := filepath.Join(stateDir, cacheDirName)
	if err := os.MkdirAll(cacheDir, xos.OwnerDirMode); err != nil {
		return "", "", crex.Wrap(ErrPull, err)
	}
	return blueprintDir, cacheDir, nil
}

// Connects to the containerd socket at path, with namespace as its default
// namespace, and opens the archive cache in cacheDir.
func openStores(path, namespace, cacheDir string) (*containerd.Client, *cache.Cache, error) {
	conn, err := containerd.New(path,
		containerd.WithDefaultNamespace(namespace),
		containerd.WithDefaultRuntime(runcV2Runtime),
		containerd.WithTimeout(connectTimeout),
	)
	if err != nil {
		return nil, nil, crex.Wrap(agent.ErrUnavailable, err)
	}
	archives, err := cache.Open(cacheDir)
	if err != nil {
		conn.Close()
		return nil, nil, crex.Wrap(ErrPull, err)
	}
	return conn, archives, nil
}

// Checks that containerd is serving requests.
//
// Gives up after [healthTimeout], since the containerd client otherwise waits
// for the connection to recover.
func (a *Agent) Health(ctx context.Context) error {
	if err := a.checkOpen(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, healthTimeout)
	defer cancel()

	serving, err := a.conn.IsServing(ctx)
	if err != nil {
		return crex.Wrap(agent.ErrUnavailable, err)
	}
	if !serving {
		return crex.Newf(agent.ErrUnavailable, "containerd is not serving")
	}
	return nil
}

// Stops supervising blueprints, closes the sockets of the workers, then
// closes the archive cache and the containerd connection.
//
// Does not affect images, containers, or blueprints. Workers keep running
// without supervision and without sockets until [Agent.Restore] starts them
// again from their images at the next start. After Close, every other method
// fails with an error wrapping [agent.ErrClosed], and closing again does
// nothing and returns nil.
func (a *Agent) Close() error {
	if a.closed.Swap(true) {
		return nil
	}
	a.blueprintOps.Lock()
	defer a.blueprintOps.Unlock()
	a.endSupervision()
	return errors.Join(
		crex.Wrap(ErrPull, a.cache.Close()),
		a.conn.Close(),
	)
}

// Stops supervising every blueprint and closes the sockets of their workers.
// The caller must hold a.blueprintOps.
func (a *Agent) endSupervision() {
	a.mu.Lock()
	all := make([]*blueprint, 0, len(a.blueprints))
	for _, b := range a.blueprints {
		all = append(all, b)
	}
	a.mu.Unlock()
	for _, b := range all {
		if b.cancel != nil {
			b.cancel()
		}
		b.done.Wait()
		closeSockets(b)
	}
}

// Returns [agent.ErrClosed] once [Agent.Close] has been called.
func (a *Agent) checkOpen() error {
	if a.closed.Load() {
		return agent.ErrClosed
	}
	return nil
}

// Adds [agent.ErrUnavailable] to *err when containerd could not be reached.
//
// The exported methods that call containerd defer it, so a request that fails
// only because containerd is down is answered as unavailable, and may be tried
// again.
func tagUnavailable(err *error) {
	if *err != nil && errdefs.IsUnavailable(*err) && !errors.Is(*err, agent.ErrUnavailable) {
		*err = crex.From(*err).
			Is(agent.ErrUnavailable).
			Transient().
			Err()
	}
}
