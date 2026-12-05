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
	"strconv"
	"syscall"
	"time"

	"github.com/alecthomas/kong"
	"github.com/cruciblehq/cruxd/agent"
	"github.com/cruciblehq/cruxd/cmd/cruxd/internal"
	"github.com/cruciblehq/cruxd/server"
	specagent "github.com/cruciblehq/spec/agent"
	"github.com/cruciblehq/spec/trust"
	"github.com/cruciblehq/utils-go/crex"
	"github.com/cruciblehq/utils-go/httpx"
)

// Settings of cruxd, read from its command line.
type options struct {

	// Port the agent protocol is served on.
	Port int `default:"${port}" help:"Port the agent protocol is served on."`

	// Path of the enrollment data. Whoever provisions the instance writes the
	// data and passes its path. Empty when there is no enrollment data.
	Enrollment string `type:"path" help:"Path of the enrollment data."`

	// Whether the agent refuses local resources. Instances that serve requests
	// Crucible does not fully trust set it, so no request can make the agent
	// read files on the instance.
	NoLocalResources bool `help:"Refuse local resources, whose packages are read from files on the instance."`

	// Prints the version and exits.
	Version kong.VersionFlag `help:"Show version information."`
}

// Checks that the port is in range. Kong calls it after parsing.
func (o *options) Validate() error {
	if o.Port < 1 || o.Port > 65535 {
		return crex.Newf(ErrInvalidPort, "port %d is not between 1 and 65535", o.Port)
	}
	return nil
}

// Reads the options from args, the command line arguments without the
// program name.
//
// Fails when a flag is unknown or has an invalid value, or the port is out of
// range. Help and version are printed, and the program exits.
func parseOptions(args []string) (options, error) {
	var opts options
	parser, err := kong.New(&opts,
		kong.Name("cruxd"),
		kong.Description("Crucible agent.\n\nServes the agent protocol to crux on an instance."),
		kong.Vars{
			"port":    strconv.Itoa(specagent.DefaultPort),
			"version": internal.Build.String(),
		},
	)
	if err != nil {
		return options{}, err
	}
	if _, err := parser.Parse(args); err != nil {
		return options{}, err
	}
	return opts, nil
}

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

// Loads the agent identity, starts the agent on containerd, and serves the
// agent protocol until interrupted.
func main() {
	logger := newLogger()

	opts, err := parseOptions(os.Args[1:])
	if err != nil {
		crex.LogError(logger, crex.From(err).
			Description("cannot read the arguments").
			Recovery("Run 'cruxd --help' to see the valid arguments.").
			Blame(crex.BlameUser).
			Err())
		os.Exit(2)
	}

	id, err := server.LoadIdentity(stateDir, opts.Enrollment)
	if err != nil {
		crex.LogError(logger, identityError(err))
		os.Exit(1)
	}
	if !id.Enrolled() {
		logger.Info("agent is not enrolled, serving enrollment only")
	}

	client, err := agent.New(agent.DefaultSocket, agent.DefaultNamespace, filepath.Join(stateDir, blueprintDir), filepath.Join(stateDir, cacheDir), !opts.NoLocalResources)
	if err != nil {
		crex.LogError(logger, crex.From(err).
			Description("cannot start the agent").
			Recovery("Check that containerd serves %s and that %s can be written, then restart cruxd.", agent.DefaultSocket, stateDir).
			Err())
		os.Exit(1)
	}
	defer client.Close()
	if err := client.Prune(context.Background()); err != nil {
		crex.LogError(logger, crex.From(err).
			Description("cannot remove containers left by an earlier run").
			Recovery("Check that containerd is running, then restart cruxd.").
			Err())
		os.Exit(1)
	}
	if err := client.Restore(context.Background()); err != nil {
		crex.LogError(logger, crex.From(err).
			Description("cannot restore blueprints").
			Recovery("Check that containerd is running and that the records in %s can be read, then restart cruxd.", filepath.Join(stateDir, blueprintDir)).
			Err())
		os.Exit(1)
	}

	build := server.Build{
		Version: internal.Build.Version(),
		Commit:  internal.Build.Commit(),
	}

	s := server.New(client, id, build)
	run(logger, newServer(opts.Port, s, s.TLSConfig()))
}

// Builds the logger.
//
// Records are written to stderr as JSON lines with all their attributes. The
// level is debug for debug builds and info otherwise.
func newLogger() *slog.Logger {
	level := slog.LevelInfo
	if internal.Debug {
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

// Serves until a termination signal arrives, then shuts down gracefully.
func run(logger *slog.Logger, srv *http.Server) {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	logger.Info("starting cruxd",
		"addr", srv.Addr,
		"version", internal.Build.String(),
	)
	if err := httpx.Serve(ctx, srv, shutdownTimeout); err != nil {
		crex.LogError(logger, crex.From(crex.Explain(err)).
			Description("cannot serve the agent protocol").
			Detail("address", srv.Addr).
			Err())
		os.Exit(1)
	}
	logger.Info("cruxd stopped")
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
