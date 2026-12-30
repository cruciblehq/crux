package main

import (
	"github.com/alecthomas/kong"
	"github.com/cruciblehq/crux/cmd/logflags"
)

// Settings of cruxw, read from its command line.
type options struct {
	Log     logflags.Flags   `embed:""`                         // Flags that set how cruxw logs.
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
