package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/cruciblehq/crux/cruxd/agent"
	"github.com/cruciblehq/crux/cruxd/server"
	"github.com/cruciblehq/crux/cruxd/workload"
	"github.com/cruciblehq/crux/spec/trust"
	"github.com/cruciblehq/crux/utils/crex"
	"github.com/cruciblehq/crux/utils/httpx"
)

// Server timeouts.
const (
	readHeaderTimeout = 15 * time.Second  // Timeout for reading request headers.
	idleTimeout       = 120 * time.Second // Idle time before a keep-alive connection is closed.
	shutdownTimeout   = 10 * time.Second  // Grace period for in-flight requests to finish during shutdown.
)

// Directory holding the agent identity once enrolled.
const stateDir = "/var/lib/cruxd"

// Subdirectories of [stateDir] the agent keeps its blueprints and archives in.
const (
	blueprintDir = "blueprints" // Record of each blueprint.
	cacheDir     = "cache"      // Archives of pulled services.
)

// Directory holding the socket of each worker. It lives in memory, since
// sockets do not outlive cruxd.
const socketDir = "/run/cruxd/sockets"

// Runs the command of the command line: the agent, which loads its identity,
// starts on containerd, and serves the agent protocol until interrupted, or the
// companion of a worker, which the agent starts.
func main() {
	logger := newLogger()
	slog.SetDefault(logger)

	_, ctx, err := parseCommandLine(os.Args[1:])
	if err != nil {
		crex.LogError(logger, crex.From(err).
			Description("cannot read the arguments").
			Recovery("Run 'cruxd --help' to see the valid arguments.").
			Blame(crex.BlameUser).
			Err())
		os.Exit(2)
	}
	if err := ctx.Run(logger); err != nil {
		crex.LogError(logger, err)
		os.Exit(1)
	}
}

// Loads the agent identity, starts the agent, and serves the agent protocol
// with opts until a termination signal arrives.
func serve(logger *slog.Logger, opts options) error {
	id, err := server.LoadIdentity(stateDir, opts.Enrollment)
	if err != nil {
		return identityError(err)
	}
	if !id.Enrolled() {
		logger.Info("agent is not enrolled, serving enrollment only")
	}

	client, err := startAgent(opts)
	if err != nil {
		return err
	}
	defer client.Close()

	build := server.Build{
		Version: Build.Version(),
		Commit:  Build.Commit(),
	}
	s := server.New(client, id, build)
	return run(logger, newServer(opts.Port, s, s.TLSConfig()))
}

// Starts the agent on containerd with opts, removes the containers an earlier
// run left, and restores the blueprints of the instance.
func startAgent(opts options) (*agent.Client, error) {
	workloads, err := workload.NewServer(socketDir)
	if err != nil {
		return nil, crex.From(err).
			Recovery("Check that %s can be written, then restart cruxd.", socketDir).
			Err()
	}
	client, err := agent.New(agent.DefaultSocket, agent.DefaultNamespace, filepath.Join(stateDir, blueprintDir), filepath.Join(stateDir, cacheDir), workloads, !opts.NoLocalResources)
	if err != nil {
		return nil, crex.From(err).
			Description("cannot start the agent").
			Recovery("Check that containerd serves %s and that %s can be written, then restart cruxd.", agent.DefaultSocket, stateDir).
			Err()
	}
	if err := client.Prune(context.Background()); err != nil {
		client.Close()
		return nil, crex.From(err).
			Description("cannot remove containers left by an earlier run").
			Recovery("Check that containerd is running, then restart cruxd.").
			Err()
	}
	if err := client.Restore(context.Background()); err != nil {
		client.Close()
		return nil, crex.From(err).
			Description("cannot restore blueprints").
			Recovery("Check that containerd is running and that the records in %s can be read, then restart cruxd.", filepath.Join(stateDir, blueprintDir)).
			Err()
	}
	return client, nil
}

// Builds the logger.
//
// Records are written to stderr as JSON lines with all their attributes. The
// level is debug for debug builds and info otherwise.
func newLogger() *slog.Logger {
	level := slog.LevelInfo
	if Debug {
		level = slog.LevelDebug
	}
	return slog.New(crex.NewHandler(level).SetFormatter(&crex.JSONFormatter{Verbose: true}))
}

// Builds the HTTPS server for handler on port.
func newServer(port int, handler http.Handler, tlsConfig *tls.Config) *http.Server {
	return &http.Server{
		Addr:      fmt.Sprintf(":%d", port),
		Handler:   handler,
		TLSConfig: tlsConfig,

		// Request and response bodies can be large (e.g., image archives) and
		// long (e.g., streaming exec), so r/w timeouts are left unset.
		ReadHeaderTimeout: readHeaderTimeout,
		IdleTimeout:       idleTimeout,
	}
}

// Serves srv until a termination signal arrives, then shuts it down
// gracefully.
func run(logger *slog.Logger, srv *http.Server) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	logger.Info("starting cruxd",
		"addr", srv.Addr,
		"version", Build.String(),
	)
	if err := httpx.Serve(ctx, srv, shutdownTimeout); err != nil {
		return crex.From(crex.Explain(err)).
			Description("cannot serve the agent protocol").
			Detail("address", srv.Addr).
			Err()
	}
	logger.Info("cruxd stopped")
	return nil
}

const descIdentity = "cannot load the agent identity"

// Wraps err, the failure to load the agent identity, with a description, a
// recovery, and who is at fault.
//
// Missing enrollment data is the fault of whoever starts cruxd, who must pass
// it. Enrollment data that is not valid, and a saved identity that cannot be
// read, come from the provisioning of the instance, which is the environment
// of cruxd.
func identityError(err error) error {
	b := crex.From(err).Description(descIdentity)
	switch {
	case errors.Is(err, server.ErrMissingEnrollment):
		b.Recovery("Start cruxd with --enrollment set to the path of the enrollment data.").
			Blame(crex.BlameUser)
	case errors.Is(err, trust.ErrInvalidEnrollment):
		b.Recovery("Provision the instance again with new enrollment data.").
			Blame(crex.BlameSystem)
	case errors.Is(err, server.ErrInvalidIdentity):
		b.Recovery("Check the files in %s. If they are damaged, create the instance again.", stateDir).
			Blame(crex.BlameSystem)
	default:
		b.Recovery("Check that %s can be read and written, then restart cruxd.", stateDir)
	}
	return b.Err()
}
