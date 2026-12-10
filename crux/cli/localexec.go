package cli

import (
	"context"
	"os"

	"github.com/cruciblehq/crux/crux/compute"
)

// Represents the 'crux local exec' command.
type LocalExecCmd struct {
	Command []string `arg:"" required:"" passthrough:"" help:"Command and arguments to run inside the local instance."`
}

// Executes a command inside the local instance and prints its output.
//
// The process exit code is propagated from the executed command.
func (c *LocalExecCmd) Run(ctx context.Context) error {
	p, err := compute.ProviderFor(compute.Local)
	if err != nil {
		return localExecError(err)
	}
	name := compute.DefaultLocalInstanceID()

	cmd := stripArgSeparator(c.Command)

	exitCode, err := p.ExecInstance(ctx, name, os.Stdout, os.Stderr, cmd[0], cmd[1:]...)
	if err != nil {
		return localExecError(err)
	}

	if exitCode != 0 {
		os.Exit(exitCode)
	}
	return nil
}

// Classifies an error of 'exec' ([localError]).
func localExecError(err error) error {
	return localError(err, "cannot run command in local instance", "Run 'crux local start' to start the local instance first.")
}
