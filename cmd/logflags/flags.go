package logflags

// Flags that set how a program logs, as [crex.LogOptions] holds them.
type Flags struct {
	Quiet   bool `short:"q" help:"Suppress informational output."` // Whether to write only warnings and errors.
	Verbose bool `short:"v" help:"Enable verbose output."`         // Whether to write every fact of each record.
	Debug   bool `short:"d" help:"Enable debug output."`           // Whether to write debug records.
	JSON    bool `name:"json" help:"Write the log as JSON lines."` // Whether to write JSON lines rather than text.
}

// Returns the flags that are set as command line arguments, for a program
// that takes the same flags.
func (f Flags) Args() []string {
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
