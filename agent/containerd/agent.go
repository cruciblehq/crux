package containerd

import (
	"context"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	containerd "github.com/containerd/containerd/v2/client"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/agent/containerd/netns"
	"github.com/cruciblehq/crux/companion/supervisor"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest/bundle"
	"github.com/cruciblehq/crux/registry/cache"
	"github.com/cruciblehq/crux/retry"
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
	cacheDirName     = "cache"      // Bundles of pulled services.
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
// An Agent is opened with [Open] and must be closed when no longer needed. It
// keeps its own containerd connection. After [Agent.Close], every method fails
// with [agent.ErrClosed].
type Agent struct {
	conn             *containerd.Client                // Containerd connection.
	namespace        string                            // Containerd namespace for images and the containers created with [Agent.CreateContainer].
	blueprintDir     string                            // Directory holding each blueprint's record.
	netnsDir         string                            // Directory holding each container's network namespace.
	resolvConf       string                            // Resolver's configuration that every worker container sees.
	links            *netns.Conn                       // Routing netlink of the instance's network namespace.
	forwarding       *concession                       // Concession of the instance that forwards packets between containers ([newForwarding]).
	boundConnections *concession                       // Concession of the firewall for the connections bindings ask for ([newBoundConnections]).
	prefix           netip.Prefix                      // The instance's unique local /48, of which each running blueprint takes a /64.
	endpointSubnet   netip.Prefix                      // The /64 of prefix that holds endpoints' virtual addresses.
	firewallMu       sync.Mutex                        // Serializes updates of the instance's firewall.
	sockets          *supervisor.Connector             // Connects each worker to the agent through a socket of its own.
	ids              *idPool                           // Blocks of user and group IDs of workers and of leases' containers.
	cacheDir         string                            // The bundle cache's directory.
	cache            *cache.Cache                      // Bundle cache used when pulling services.
	localResources   bool                              // Whether services may be local resources.
	restarts         retry.Backoff                     // Delays before a worker's restarts, copied for each worker.
	blueprintOps     sync.Mutex                        // Serializes creating, starting, stopping, restoring, and deleting blueprints.
	mu               sync.Mutex                        // Protects leases, containers, blueprints, and whether each blueprint is running.
	leases           map[agent.LeaseID]*lease          // Leases created with [Agent.CreateLease].
	containers       map[agent.ContainerID]*container  // Containers created with [Agent.CreateContainer].
	blueprints       map[bundle.BlueprintID]*blueprint // Blueprints on the instance.
	closed           atomic.Bool                       // Whether Close was called.
}

// Connects to containerd and returns the agent.
//
// Containers use runc v2 as the OCI runtime. In cfg's state directory, the
// agent keeps each blueprint's record so [Agent.Restore] restore them, and
// the bundles of pulled services. In its runtime directory, it keeps each
// container's network namespace, and deletes the namespaces an earlier agent
// left ([openNetworking]), and the resolver's configuration of worker
// containers ([writeResolvConf]). Each directory is created when missing,
// reachable only by the current user. sockets opens each worker's socket.
// The cache is locked until [Agent.Close]. Fails with [ErrInvalidConfig]
// when cfg is not valid and stops trying to connect after [connectTimeout],
// in which case it returns [agent.ErrUnavailable].
func Open(cfg Config, sockets *supervisor.Connector) (*Agent, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	restarts, err := newRestartBackoff()
	if err != nil {
		return nil, err
	}
	blueprintDir, cacheDir, err := makeAllStateDirs(cfg.StateDir)
	if err != nil {
		return nil, err
	}
	netnsDir, links, prefix, endpointSubnet, err := openNetworking(cfg.RuntimeDir)
	if err != nil {
		return nil, err
	}
	resolvConf, err := writeResolvConf(cfg.RuntimeDir)
	if err != nil {
		_ = links.Close()
		return nil, err
	}
	conn, archives, err := openAllStores(cfg.ContainerdSocket, cfg.Namespace, cacheDir)
	if err != nil {
		_ = links.Close()
		return nil, err
	}
	return &Agent{
		conn:             conn,
		namespace:        cfg.Namespace,
		blueprintDir:     blueprintDir,
		netnsDir:         netnsDir,
		resolvConf:       resolvConf,
		links:            links,
		forwarding:       newForwarding(),
		boundConnections: newBoundConnections(),
		prefix:           prefix,
		endpointSubnet:   endpointSubnet,
		sockets:          sockets,
		ids:              newIDPool(),
		cacheDir:         cacheDir,
		cache:            archives,
		localResources:   cfg.LocalResources,
		restarts:         *restarts,
		leases:           make(map[agent.LeaseID]*lease),
		containers:       make(map[agent.ContainerID]*container),
		blueprints:       make(map[bundle.BlueprintID]*blueprint),
	}, nil
}

// Creates the directories of stateDir that hold the blueprint records and
// the bundle cache, reachable only by the current user, and returns them.
func makeAllStateDirs(stateDir string) (string, string, error) {
	blueprintDir := filepath.Join(stateDir, blueprintDirName)
	if err := os.MkdirAll(blueprintDir, xos.OwnerDirMode); err != nil {
		return "", "", crex.Wrapf(ErrBlueprint, crex.Explain(err), "directory %s could not be created", blueprintDir)
	}
	cacheDir := filepath.Join(stateDir, cacheDirName)
	if err := os.MkdirAll(cacheDir, xos.OwnerDirMode); err != nil {
		return "", "", crex.Wrapf(ErrPull, crex.Explain(err), "directory %s could not be created", cacheDir)
	}
	return blueprintDir, cacheDir, nil
}

// Connects to the containerd socket at path, with namespace as its default
// namespace, and opens the bundle cache in cacheDir.
func openAllStores(path, namespace, cacheDir string) (*containerd.Client, *cache.Cache, error) {
	conn, err := containerd.New(path,
		containerd.WithDefaultNamespace(namespace),
		containerd.WithDefaultRuntime(runcV2Runtime),
		containerd.WithTimeout(connectTimeout),
	)
	if err != nil {
		return nil, nil, crex.Wrapf(agent.ErrUnavailable, err, "containerd could not be reached at %s", path)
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
func (a *Agent) Health(ctx context.Context) (err error) {
	defer describe(&err, "failed to check that containerd is serving")
	if err := a.checkOpen(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, healthTimeout)
	defer cancel()

	serving, err := a.conn.IsServing(ctx)
	if err != nil {
		return crex.Wrapf(agent.ErrUnavailable, err, "containerd did not answer")
	}
	if !serving {
		return crex.Newf(agent.ErrUnavailable, "containerd is not serving")
	}
	return nil
}

// Stops supervising blueprints, closes the workers' sockets, then closes the
// bundle cache, the connection to the instance's routing netlink, and the
// containerd connection.
//
// Does not affect images, containers, or blueprints. Workers keep running
// without supervision and without sockets until [Agent.Restore] starts them
// again from their images at the next start. After Close, every other method
// fails with [agent.ErrClosed], and closing again does
// nothing and returns nil.
func (a *Agent) Close() (err error) {
	defer describe(&err, "failed to close the agent")
	if a.closed.Swap(true) {
		return nil
	}
	a.blueprintOps.Lock()
	defer a.blueprintOps.Unlock()
	a.endSupervision()
	return errors.Join(
		crex.Wrap(ErrPull, a.cache.Close()),
		crex.Wrap(ErrBlueprint, a.links.Close()),
		a.conn.Close(),
	)
}

// Returns [agent.ErrClosed] once [Agent.Close] has been called.
func (a *Agent) checkOpen() error {
	if a.closed.Load() {
		return agent.ErrClosed
	}
	return nil
}
