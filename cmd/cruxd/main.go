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

	"github.com/alecthomas/kong"
	"github.com/cruciblehq/crux/agent/containerd"
	"github.com/cruciblehq/crux/agent/server"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/httpx"
	"github.com/cruciblehq/crux/trust"
	"github.com/cruciblehq/crux/worker/socket"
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

// Name of the program, in its usage and its log.
const programName = "cruxd"

// Exit codes of cruxd.
const (
	exitSuccess = 0 // cruxd stopped when asked.
	exitFailure = 1 // cruxd failed.
	exitUsage   = 2 // The command line is wrong.
)

// Starts the log, reads the command line, and serves the agent protocol until
// interrupted.
func main() {
	log := crex.NewLogger(programName, debugBuild, quietBuild)
	slog.SetDefault(log.Logger)

	var opts options
	kong.Parse(&opts, parserOptions()...)
	log.Start(crex.LogOptions(opts.Log))

	log.Info("starting cruxd",
		"version", buildInfo.String(),
		"port", opts.Port,
	)
	if err := serve(log.Logger, opts); err != nil {
		crex.LogError(log.Logger, err)
		os.Exit(exitFailure)
	}
}

// Exits cruxd for kong.
//
// kong exits with a code other than 0 only when the command line does not
// parse, which is [exitUsage].
func exitParse(code int) {
	if code != exitSuccess {
		code = exitUsage
	}
	os.Exit(code)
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

	agent, err := startAgent(opts)
	if err != nil {
		return err
	}
	defer agent.Close()

	build := server.Build{
		Version: buildInfo.Version(),
		Commit:  buildInfo.Commit(),
	}
	s := server.New(agent, id, build)
	return run(logger, newServer(opts.Port, s, s.TLSConfig()))
}

// Starts the agent on containerd with opts, removes the containers an earlier
// run left, and restores the blueprints of the instance.
func startAgent(opts options) (*containerd.Agent, error) {
	sockets, err := socket.NewOpener(socketDir, opts.Cruxw)
	if err != nil {
		return nil, crex.From(err).
			Recovery("Check that %s can be written, then restart cruxd.", socketDir).
			Err()
	}
	agent, err := containerd.New(
		containerd.DefaultSocket,
		containerd.DefaultNamespace,
		filepath.Join(stateDir, blueprintDir),
		filepath.Join(stateDir, cacheDir),
		sockets,
		!opts.NoLocalResources,
	)
	if err != nil {
		return nil, crex.From(err).
			Description("cannot start the agent").
			Recovery("Check that containerd serves %s and that %s can be written, then restart cruxd.", containerd.DefaultSocket, stateDir).
			Err()
	}
	if err := agent.Prune(context.Background()); err != nil {
		agent.Close()
		return nil, crex.From(err).
			Description("cannot remove containers left by an earlier run").
			Recovery("Check that containerd is running, then restart cruxd.").
			Err()
	}
	if err := agent.Restore(context.Background()); err != nil {
		agent.Close()
		return nil, crex.From(err).
			Description("cannot restore blueprints").
			Recovery("Check that containerd is running and that the records in %s can be read, then restart cruxd.", filepath.Join(stateDir, blueprintDir)).
			Err()
	}
	return agent, nil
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
// gracefully. A second signal stops cruxd at once.
func run(logger *slog.Logger, srv *http.Server) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	context.AfterFunc(ctx, stop)

	if err := httpx.Serve(ctx, srv, shutdownTimeout); err != nil {
		return crex.From(crex.Explain(err)).
			Description("cannot serve the agent protocol").
			Detail("address", srv.Addr).
			Err()
	}
	logger.Info("cruxd stopped")
	return nil
}

// Wraps err, the failure to load the agent identity, with a description, a
// recovery, and who is at fault.
//
// Missing enrollment data is the fault of whoever starts cruxd, who must pass
// it. Enrollment data that is not valid, and a saved identity that cannot be
// read, come from the provisioning of the instance, which is the environment
// of cruxd.
func identityError(err error) error {
	b := crex.From(err).Description("cannot load the agent identity")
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
