package main

import (
	"strconv"

	"github.com/alecthomas/kong"
	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/crex"
)

// Settings of cruxd, read from its command line.
type options struct {

	// Port the agent protocol is served on.
	Port int `default:"${port}" help:"Port the agent protocol is served on."`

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
// Fails when a flag is unknown, missing, or has an invalid value, when the
// cruxw program does not exist, or when the port is out of range. Help and
// version are printed, and the program exits.
func parseOptions(args []string) (options, error) {
	var opts options
	parser, err := kong.New(&opts,
		kong.Name("cruxd"),
		kong.Description("Crucible agent.\n\nServes the agent protocol to crux on an instance."),
		kong.Vars{
			"port":    strconv.Itoa(agent.DefaultPort),
			"version": Build.String(),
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
