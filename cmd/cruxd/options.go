package main

import (
	"strconv"

	"github.com/alecthomas/kong"
	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/crex"
)

// Flags that set how cruxd logs, as [crex.LogOptions] holds them.
type logFlags struct {
	Quiet   bool `short:"q" help:"Suppress informational output."` // Whether to write only warnings and errors.
	Verbose bool `short:"v" help:"Enable verbose output."`         // Whether to write every fact of each record.
	Debug   bool `short:"d" help:"Enable debug output."`           // Whether to write debug records.
	JSON    bool `name:"json" help:"Write the log as JSON lines."` // Whether to write JSON lines rather than text.
}

// Returns the flags that are set as command line arguments, for cruxw, which
// takes the same flags.
func (f logFlags) args() []string {
	var args []string
	if f.Quiet {
		args = append(args, "--quiet")
	}
	if f.Verbose {
		args = append(args, "--verbose")
	}
	if f.Debug {
		args = append(args, "--debug")
	}
	if f.JSON {
		args = append(args, "--json")
	}
	return args
}

// Settings of cruxd, read from its command line.
type options struct {

	// Port the agent protocol is served on when systemd passes no socket.
	Port int `default:"${port}" help:"Port the agent protocol is served on when systemd passes no socket."`

	// Path of the enrollment data. Whoever provisions the instance writes the
	// data and passes its path. Empty when there is no enrollment data.
	Enrollment string `type:"path" help:"Path of the enrollment data."`

	// Path of the cruxw program, which the agent starts for each worker to
	// serve its socket. Whoever provisions the instance installs the program
	// and passes its path.
	Cruxw string `type:"existingfile" required:"" help:"Path of the cruxw program, which serves the socket of each worker."`

	// Whether the agent refuses local resources. Instances that serve requests
	// Crucible does not fully trust set it, so no request can make the agent
	// read files on the instance.
	NoLocalResources bool `help:"Refuse local resources, whose packages are read from files on the instance."`

	// Flags that set how cruxd logs.
	Log logFlags `embed:""`

	// Prints the version and exits.
	Version kong.VersionFlag `help:"Show version information."`
}

// Checks that the port is in range. Kong calls it after parsing.
func (o *options) Validate() error {
	if o.Port < 1 || o.Port > 65535 {
		return crex.Newf(errInvalidPort, "port %d is not between 1 and 65535", o.Port)
	}
	return nil
}

// Returns the options kong reads the command line of cruxd with.
//
// A command line that does not parse makes kong print the usage and exit with
// [exitUsage]. Help and version are printed, and the program exits.
func parserOptions() []kong.Option {
	return []kong.Option{
		kong.Name(programName),
		kong.Description("Crucible agent.\n\nServes the agent protocol to crux on an instance."),
		kong.UsageOnError(),
		kong.Vars{
			"port":    strconv.Itoa(agent.DefaultPort),
			"version": buildInfo.String(),
		},
		kong.Exit(exitParse),
	}
}
