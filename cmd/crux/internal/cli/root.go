package cli

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/alecthomas/kong"
	"github.com/cruciblehq/crux/cmd/crux/internal"
	"github.com/cruciblehq/utils-go/crex"
	"github.com/cruciblehq/utils-go/file"
	"github.com/cruciblehq/utils-go/httpx"
)

// Exit codes of crux, as shells and most command line programs use them.
const (
	exitSuccess     = 0   // The command succeeded.
	exitFailure     = 1   // The command failed.
	exitUsage       = 2   // The command line is wrong.
	exitInterrupted = 130 // The user interrupted the command, as 128 plus the number of SIGINT.
)

// Represents the root command for the Crux CLI.
var RootCmd struct {
	Context          string `short:"C" help:"Run as if crux was started in the given directory." default:"."`
	Quiet            bool   `short:"q" help:"Suppress informational output."`
	Verbose          bool   `short:"v" help:"Enable verbose output."`
	Debug            bool   `short:"d" help:"Enable debug output."`
	NoLocalResources bool   `help:"Refuse local resources, whose packages are read from files on this machine."`

	Init     InitCmd     `cmd:"" help:"Scaffold a new resource in the working directory."`
	Build    BuildCmd    `cmd:"" help:"Build a Crucible resource and pack it into its package archive."`
	Deploy   DeployCmd   `cmd:"" help:"Deploy a built blueprint or service through a provider."`
	Undeploy UndeployCmd `cmd:"" help:"Stop and remove a deployed blueprint or service."`
	Push     PushCmd     `cmd:"" help:"Push a resource package to a registry."`
	Unpush   UnpushCmd   `cmd:"" help:"Remove a private release from a registry."`
	Pull     PullCmd     `cmd:"" help:"Pull a resource from a registry into the local cache."`
	Import   ImportCmd   `cmd:"" help:"Pull a remote OCI image and save it as a local archive."`
	Cache    CacheCmd    `cmd:"" help:"Manage the local resource cache."`
	Registry RegistryCmd `cmd:"" help:"Manage the registries crux pushes to and pulls from."`
	Local    LocalCmd    `cmd:"" help:"Manage the local environment."`
	Version  VersionCmd  `cmd:"" help:"Show version information."`
}

// Parses arguments, runs the command, and returns the exit code of crux.
//
// A command line that does not parse makes kong print the usage and exit with
// [exitUsage].
func Execute(ctx context.Context) int {

	kongCtx := kong.Parse(&RootCmd,
		kong.Name("crux"),
		kong.Description("Crucible resource manager.\n\nBuild, run, and distribute Crucible resources."),
		kong.UsageOnError(),
		kong.Vars{
			"version": internal.Build.String(),
		},
		kong.BindTo(ctx, (*context.Context)(nil)),
		kong.Exit(exitParse),
	)

	configureLogger()

	// Resolve -C to an absolute path so all downstream consumers get a fully
	// qualified path.
	if abs, err := filepath.Abs(RootCmd.Context); err == nil {
		RootCmd.Context = abs
	}

	return finish(kongCtx.Command(), kongCtx.Run())
}

// Exits crux for kong.
//
// kong exits with a code other than 0 only when the command line does not
// parse, which is [exitUsage].
func exitParse(code int) {
	if code != exitSuccess {
		code = exitUsage
	}
	os.Exit(code)
}

// Shows how command ended, and returns the exit code of crux.
//
// An interrupted command is not a failure. Any other error is shown with the
// request under which a server logged it, if any. crux offers a report when
// the developers are at fault or nobody could tell who is, since then the
// cause may be in crux ([offerReport]).
func finish(command string, err error) int {
	switch {
	case err == nil:
		return exitSuccess
	case errors.Is(err, context.Canceled):
		slog.Info("interrupted")
		return exitInterrupted
	}
	crex.LogError(slog.Default(), err)
	if id, ok := crex.DetailOf(err, httpx.RequestIDKey); ok {
		slog.Debug(fmt.Sprintf("The server logged this failure under request %v.", id))
	}
	if crex.IsReportable(err) {
		offerReport(command, err)
	}
	return exitFailure
}

// Configures the global logger based on CLI flags.
func configureLogger() {
	handler, ok := slog.Default().Handler().(crex.Handler)
	if !ok {
		return // Not a crex.Handler, nothing to configure
	}

	// Configure formatter
	formatter := crex.NewPrettyFormatter(file.IsTerminal(os.Stderr))
	formatter.Verbose = RootCmd.Verbose

	// Configure level
	if RootCmd.Debug {
		internal.LogLevel.Set(slog.LevelDebug)
	} else if RootCmd.Quiet {
		internal.LogLevel.Set(slog.LevelWarn)
	} else {
		internal.LogLevel.Set(slog.LevelInfo)
	}

	// Commit
	handler.SetFormatter(formatter)
	handler.SetStream(os.Stderr)
	handler.Flush()
}
