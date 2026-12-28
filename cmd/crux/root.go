package main

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"

	"github.com/alecthomas/kong"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/xhttp"
)

// Flags that set how crux logs, as [crex.LogOptions] holds them.
type logFlags struct {
	Quiet   bool `short:"q" help:"Suppress informational output."` // Whether to write only warnings and errors.
	Verbose bool `short:"v" help:"Enable verbose output."`         // Whether to write every fact of each record.
	Debug   bool `short:"d" help:"Enable debug output."`           // Whether to write debug records.
	JSON    bool `name:"json" help:"Write the log as JSON lines."` // Whether to write JSON lines rather than text.
}

// Represents the root command for the Crux CLI.
var rootCmd struct {
	Context          string           `short:"C" help:"Run as if crux was started in the given directory." default:"."`
	Log              logFlags         `embed:""`
	NoLocalResources bool             `help:"Refuse local resources, whose bundles are read from files on this machine."`
	VersionFlag      kong.VersionFlag `name:"version" help:"Show version information."`

	Init     InitCmd     `cmd:"" help:"Scaffold a new resource in the working directory."`
	Build    BuildCmd    `cmd:"" help:"Build a Crucible resource and pack it into its bundle."`
	Deploy   DeployCmd   `cmd:"" help:"Deploy a built blueprint or service through a provider."`
	Undeploy UndeployCmd `cmd:"" help:"Stop and remove a deployed blueprint or service."`
	Push     PushCmd     `cmd:"" help:"Push a resource bundle to a registry."`
	Unpush   UnpushCmd   `cmd:"" help:"Remove a private release from a registry."`
	Pull     PullCmd     `cmd:"" help:"Pull a resource from a registry into the local cache."`
	Import   ImportCmd   `cmd:"" help:"Pull a remote OCI image and save it as a local archive."`
	Cache    CacheCmd    `cmd:"" help:"Manage the local resource cache."`
	Registry RegistryCmd `cmd:"" help:"Manage the registries crux pushes to and pulls from."`
	Local    LocalCmd    `cmd:"" help:"Manage the local environment."`
	Version  VersionCmd  `cmd:"" help:"Show version information."`
}

// Parses arguments, starts log, runs the command, and returns the exit code
// of crux.
//
// A command line that does not parse makes kong print the usage and exit with
// [exitUsage].
func execute(ctx context.Context, log *crex.Logger) int {
	kongCtx := kong.Parse(&rootCmd,
		kong.Name(programName),
		kong.Description("Crucible resource manager.\n\nBuild, run, and distribute Crucible resources."),
		kong.UsageOnError(),
		kong.Vars{
			"version": buildInfo.String(),
		},
		kong.BindTo(ctx, (*context.Context)(nil)),
		kong.Exit(exitParse),
	)

	log.Start(crex.LogOptions(rootCmd.Log))

	// Resolve -C to an absolute path so all downstream consumers get a fully
	// qualified path.
	if abs, err := filepath.Abs(rootCmd.Context); err == nil {
		rootCmd.Context = abs
	}

	return finish(kongCtx.Command(), kongCtx.Run())
}

// Shows how command ended, and returns the exit code of crux.
//
// An interrupted command is not a failure. Any other error is shown with the
// request under which a server logged it, if any. crux keeps a report when
// the developers are at fault or nobody could tell who is, since then the
// cause may be in crux ([keepReport]).
func finish(command string, err error) int {
	switch {
	case err == nil:
		return exitSuccess
	case errors.Is(err, context.Canceled):
		slog.Info("interrupted")
		return exitInterrupted
	}
	crex.LogError(context.Background(), err)
	if id, ok := crex.DetailOf(err, xhttp.RequestIDKey); ok {
		slog.Debug("the server logged this failure", xhttp.RequestIDKey, id)
	}
	if crex.IsReportable(err) {
		keepReport(command, err)
	}
	return exitFailure
}
