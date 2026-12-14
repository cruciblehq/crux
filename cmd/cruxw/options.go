package main

import (
	"github.com/alecthomas/kong"
)

// Flags that set how cruxw logs, as [crex.LogOptions] holds them.
type logFlags struct {
	Quiet   bool `short:"q" help:"Suppress informational output."` // Whether to write only warnings and errors.
	Verbose bool `short:"v" help:"Enable verbose output."`         // Whether to write every fact of each record.
	Debug   bool `short:"d" help:"Enable debug output."`           // Whether to write debug records.
	JSON    bool `name:"json" help:"Write the log as JSON lines."` // Whether to write JSON lines rather than text.
}

// Settings of cruxw, read from its command line.
type options struct {
	Log     logFlags         `embed:""`                         // Flags that set how cruxw logs.
	Version kong.VersionFlag `help:"Show version information."` // Prints the version and exits.
}

// Returns the options kong reads the command line of cruxw with.
//
// A command line that does not parse makes kong print the usage and exit with
// [exitUsage]. Help and version are printed, and the program exits.
func parserOptions() []kong.Option {
	return []kong.Option{
		kong.Name(programName),
		kong.Description("Crucible worker.\n\nServes the socket of one worker, for cruxd."),
		kong.UsageOnError(),
		kong.Vars{
			"version": buildInfo.String(),
		},
		kong.Exit(exitParse),
	}
}
