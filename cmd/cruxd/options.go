package main

import (
	"log/slog"
	"strconv"

	"github.com/alecthomas/kong"
	"github.com/cruciblehq/crux/cruxd/workload"
	specagent "github.com/cruciblehq/crux/spec/agent"
	"github.com/cruciblehq/crux/utils/crex"
)

// Command line of cruxd.
type commandLine struct {

	// Serves the agent protocol. It runs when no command is given.
	Agent options `cmd:"" default:"withargs" help:"Serve the agent protocol (default)."`

	// Serves the socket of one worker. Only the agent starts it.
	Companion companion `cmd:"" hidden:"" help:"Serve the socket of one worker, as the agent starts it."`

	// Prints the version and exits.
	Version kong.VersionFlag `help:"Show version information."`
}

// Settings of the agent, read from its command line.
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
}

// The command that serves the socket of one worker ([workload.RunCompanion]).
type companion struct{}

// Checks that the port is in range. Kong calls it after parsing.
func (o *options) Validate() error {
	if o.Port < 1 || o.Port > 65535 {
		return crex.Newf(ErrInvalidPort, "port %d is not between 1 and 65535", o.Port)
	}
	return nil
}

// Serves the agent protocol with o until a termination signal arrives, with
// records going to logger.
func (o *options) Run(logger *slog.Logger) error {
	return serve(logger, *o)
}

// Serves the socket of one worker until the agent closes the channel to it,
// with records going to logger.
func (companion) Run(logger *slog.Logger) error {
	return workload.RunCompanion(logger)
}

// Reads the command line from args, the command line arguments without the
// program name, and returns it with the context that runs its command.
//
// Fails when a command or flag is unknown, a flag has an invalid value, or the
// port is out of range. Help and version are printed, and the program exits.
func parseCommandLine(args []string) (*commandLine, *kong.Context, error) {
	var cli commandLine
	parser, err := kong.New(&cli,
		kong.Name("cruxd"),
		kong.Description("Crucible agent.\n\nServes the agent protocol to crux on an instance."),
		kong.Vars{
			"port":    strconv.Itoa(specagent.DefaultPort),
			"version": Build.String(),
		},
	)
	if err != nil {
		return nil, nil, err
	}
	ctx, err := parser.Parse(args)
	if err != nil {
		return nil, nil, err
	}
	return &cli, ctx, nil
}
