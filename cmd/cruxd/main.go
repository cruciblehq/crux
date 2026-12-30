package main

import (
	"context"
	"crypto/tls"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/alecthomas/kong"
	"github.com/cruciblehq/crux/agent/containerd"
	"github.com/cruciblehq/crux/agent/server"
	"github.com/cruciblehq/crux/companion/supervisor"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/trust"
	"github.com/cruciblehq/crux/xhttp"
)

// Server timeouts.
const (
	readHeaderTimeout = 15 * time.Second  // Timeout for reading request headers.
	idleTimeout       = 120 * time.Second // Idle time before a keep-alive connection is closed.
	shutdownTimeout   = 10 * time.Second  // Grace period for in-flight requests to finish during shutdown.
)

// The program's name, in its usage and its log.
const programName = "cruxd"

// Description of errors from starting the agent.
const descStartAgent = "failed to start the agent"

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
	)

	if err := serve(opts); err != nil {
		crex.LogError(context.Background(), err)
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

// Opens the listener, loads the agent identity, starts the agent, and serves
// the agent protocol with opts until a termination signal arrives.
func serve(opts options) error {
	ln, err := listen(opts.Port)
	if err != nil {
		return err
	}
	defer ln.Close()

	id, err := server.LoadIdentity(identityDir(), opts.Enrollment)
	if err != nil {
		return identityError(err)
	}
	if !id.Enrolled() {
		slog.Info("agent is not enrolled, serving enrollment only")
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
	srv := newServer(s, s.TLSConfig())
	srv.RegisterOnShutdown(s.EndAllLeases)
	return run(srv, ln)
}

// Starts the agent on containerd with opts and the workers' sockets
// ([openConnector]), then recovers the instance's state ([recoverAgent]).
func startAgent(opts options) (*containerd.Agent, error) {
	sockets, err := openConnector(opts)
	if err != nil {
		return nil, err
	}
	cfg := agentConfig(opts)
	agent, err := containerd.Open(cfg, sockets)
	if err != nil {
		return nil, crex.From(err).
			Description(descStartAgent).
			Recovery("Make sure that containerd serves %s and that %s and %s can be written, then restart cruxd.", cfg.ContainerdSocket, cfg.StateDir, cfg.RuntimeDir).
			Err()
	}
	if err := recoverAgent(agent); err != nil {
		agent.Close()
		return nil, err
	}
	return agent, nil
}

// Returns the containerd agent's configuration, with cruxd's directories and opts.
func agentConfig(opts options) containerd.Config {
	return containerd.Config{
		ContainerdSocket: containerd.DefaultContainerdSocket,
		Namespace:        containerd.DefaultNamespace,
		StateDir:         agentStateDir(),
		RuntimeDir:       agentRuntimeDir(),
		LocalResources:   !opts.NoLocalResources,
	}
}

// Checks that the user and group IDs the agent assigns are free, and returns
// the connector for the workers' sockets. The companions log to journald, with
// cruxd's flags, and their failures go to logger.
func openConnector(opts options) (*supervisor.Connector, error) {
	if err := containerd.CheckIDs(); err != nil {
		return nil, crex.From(err).
			Description(descStartAgent).
			Err()
	}
	sockets, err := supervisor.OpenConnector(socketDir(), opts.Cruxw, opts.Log.Args())
	if err != nil {
		return nil, crex.From(err).
			Recovery("Make sure that %s can be written, then restart cruxd.", socketDir()).
			Err()
	}
	return sockets, nil
}

// Prunes the containers an earlier run of the agent left, and restores the
// instance's blueprints.
func recoverAgent(agent *containerd.Agent) error {
	if err := agent.Prune(context.Background()); err != nil {
		return crex.From(err).
			Description("failed to prune containers left by an earlier run").
			Recovery("Make sure that containerd is running, then restart cruxd.").
			Err()
	}
	if err := agent.Restore(context.Background()); err != nil {
		return crex.From(err).
			Description("failed to restore blueprints").
			Recovery("Make sure that containerd is running and that the blueprint records in %s can be read, then restart cruxd.", agentStateDir()).
			Err()
	}
	return nil
}

// Builds the HTTPS server for handler.
func newServer(handler http.Handler, tlsConfig *tls.Config) *http.Server {
	return &http.Server{
		Handler:   handler,
		TLSConfig: tlsConfig,

		// Request and response bodies can be large (e.g., image archives) and
		// long (e.g., streaming execution), so r/w timeouts are left unset.
		ReadHeaderTimeout: readHeaderTimeout,
		IdleTimeout:       idleTimeout,
	}
}

// Serves srv on ln until a termination signal arrives, then shuts it down
// gracefully. A second signal stops cruxd at once.
func run(srv *http.Server, ln net.Listener) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	context.AfterFunc(ctx, stop)

	slog.InfoContext(ctx, "serving the agent protocol", "address", ln.Addr().String())
	if err := xhttp.Serve(ctx, srv, ln, shutdownTimeout); err != nil {
		return crex.From(crex.Explain(err)).
			Description("failed to serve the agent protocol").
			Detail("address", ln.Addr().String()).
			Err()
	}
	slog.InfoContext(ctx, "cruxd stopped")
	return nil
}

// Wraps err, the failure to load the agent identity, with a description, a
// recovery, and who is at fault.
//
// Missing enrollment data is the fault of whoever starts cruxd, who must pass
// it. Enrollment data that is not valid, and a saved identity that cannot be
// read, come from the instance's provisioning, which is cruxd's environment.
func identityError(err error) error {
	b := crex.From(err).Description("failed to load the agent identity")
	switch {
	case errors.Is(err, server.ErrMissingEnrollment):
		b.Recovery("Start cruxd with --enrollment set to the path of the enrollment data.").
			Blame(crex.BlameUser)
	case errors.Is(err, trust.ErrInvalidEnrollment):
		b.Recovery("Provision the instance again with new enrollment data.").
			Blame(crex.BlameSystem)
	case errors.Is(err, server.ErrInvalidIdentity):
		b.Recovery("Check the files in %s. If they are damaged, create the instance again.", identityDir()).
			Blame(crex.BlameSystem)
	default:
		b.Recovery("Check that %s can be read and written, then restart cruxd.", identityDir())
	}
	return b.Err()
}
