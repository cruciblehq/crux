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
	"github.com/cruciblehq/crux/netns"
	"github.com/cruciblehq/crux/registry/cache"
	"github.com/cruciblehq/crux/retry"
	"github.com/cruciblehq/crux/worker/supervisor"
	"github.com/cruciblehq/crux/xos"
)

// Containerd configuration.
const (
	runcV2Runtime        = "io.containerd.runc.v2" // OCI runtime used for containers.
	connectTimeout       = 10 * time.Second        // Timeout for establishing the initial containerd gRPC connection.
	healthTimeout        = 5 * time.Second         // Timeout for one containerd health check.
	overlayfsSnapshotter = "overlayfs"             // Snapshotter used for all container and image operations.
)

// Subdirectories of the agent's state directory.
const (
	blueprintDirName = "blueprints" // Each blueprint's record.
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
// with [agent.ErrClosed].
type Agent struct {
	conn           *containerd.Client                  // Containerd connection.
	namespace      string                              // Containerd namespace for images and the containers created with [Agent.CreateContainer].
	blueprintDir   string                              // Directory holding each blueprint's record.
	netnsDir       string                              // Directory holding each worker run's network namespace.
	sockets        *supervisor.Connector               // Connects each worker to the agent through a socket of its own.
	ids            *idBlocks                           // Blocks of user and group IDs of workers and of the containers of leases.
	cacheDir       string                              // The archive cache's directory.
	cache          *cache.Cache                        // Archive cache used when pulling services.
	localResources bool                                // Whether services may be local resources.
	restarts       retry.Strategy                      // Delay before each restart of a worker.
	blueprintOps   sync.Mutex                          // Serializes creating, starting, stopping, restoring, and removing blueprints.
	mu             sync.Mutex                          // Protects leases, containers, blueprints, and whether each blueprint is running.
	leases         map[agent.LeaseID]*lease            // Leases created with [Agent.CreateLease].
	containers     map[agent.ContainerID]*container    // Containers created with [Agent.CreateContainer].
	blueprints     map[manifest.BlueprintID]*blueprint // Blueprints on the instance.
	closed         atomic.Bool                         // Whether Close was called.
}

// Connects to containerd and returns the agent.
//
// Containers use runc v2 as the OCI runtime. In cfg's state directory, the
// agent keeps each blueprint's record so [Agent.Restore] restore them, and
// the archives of pulled services. In its runtime directory, it keeps each
// worker run's network namespace, and removes those an earlier agent left. Each
// is a subdirectory created when missing, reachable only by the current user.
// sockets opens each worker's socket. The cache is locked until [Agent.Close].
// Fails with [ErrInvalidConfig] when cfg is not valid. Gives up connecting
// after [connectTimeout] and returns [agent.ErrUnavailable] on failure.
func New(cfg Config, sockets *supervisor.Connector) (*Agent, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	restarts, err := retry.NewExponential(minRestartDelay, 2, maxRestartDelay)
	if err != nil {
		return nil, err
	}
	blueprintDir, cacheDir, err := makeStateDirs(cfg.StateDir)
	if err != nil {
		return nil, err
	}
	netnsDir := filepath.Join(cfg.RuntimeDir, netnsDirName)
	if err := netns.ResetDir(netnsDir); err != nil {
		return nil, crex.Wrap(ErrBlueprint, err)
	}
	conn, archives, err := openStores(cfg.ContainerdSocket, cfg.Namespace, cacheDir)
	if err != nil {
		return nil, err
	}
	return &Agent{
		conn:           conn,
		namespace:      cfg.Namespace,
		blueprintDir:   blueprintDir,
		netnsDir:       netnsDir,
		sockets:        sockets,
		ids:            newIDBlocks(),
		cacheDir:       cacheDir,
		cache:          archives,
		localResources: cfg.LocalResources,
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

// Stops supervising blueprints, closes the workers' sockets, then closes the
// archive cache and the containerd connection.
//
// Does not affect images, containers, or blueprints. Workers keep running
// without supervision and without sockets until [Agent.Restore] starts them
// again from their images at the next start. After Close, every other method
// fails with [agent.ErrClosed], and closing again does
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

// Stops supervising every blueprint and closes their workers' sockets. The
// caller must hold a.blueprintOps.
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
		a.closeSockets(b)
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
// because containerd is down is answered as unavailable, and may be tried again.
func tagUnavailable(err *error) {
	if *err != nil && errdefs.IsUnavailable(*err) && !errors.Is(*err, agent.ErrUnavailable) {
		*err = crex.From(*err).
			Is(agent.ErrUnavailable).
			Transient().
			Err()
	}
}
