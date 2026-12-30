package main

import (
	"context"
	"errors"
	"os"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/agent/client"
	"github.com/cruciblehq/crux/compute"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/trust/authority"
)

// Manages the local Crucible environment: the local instance that 'crux
// deploy local' deploys to.
type LocalCmd struct {
	Start   LocalStartCmd   `cmd:"" help:"Create the local instance if needed and start it."`
	Stop    LocalStopCmd    `cmd:"" help:"Stop the local instance."`
	Restart LocalRestartCmd `cmd:"" help:"Stop the local instance if it is running, then start it."`
	Reset   LocalResetCmd   `cmd:"" help:"Delete the local instance and create it again from scratch."`
	Delete  LocalDeleteCmd  `cmd:"" help:"Delete the local instance and all its data."`
	State   LocalStateCmd   `cmd:"" help:"Show the local instance's state."`
	Exec    LocalExecCmd    `cmd:"" help:"Run a command inside the local instance."`
}

// Wraps err, a failure of a command on the local instance, with description
// and, for the common failures, a reason and a recovery.
//
// A request that the instance's state rules out is the user's fault, since
// the user asked for it. notRunning is the recovery offered when the instance
// is not running, because the right next step depends on the command. Commands
// that read the state first pass a lifecycle sentinel as err to reject requests
// that make no sense.
func localError(err error, description, notRunning string) error {
	b := crex.From(blameUserForRefusal(err)).Description(description)
	switch {
	case errors.Is(err, compute.ErrInstanceNotFound):
		b.Reason("there is no local instance").
			Recovery("Run 'crux local start' to create the local instance first.").
			Blame(crex.BlameUser)
	case errors.Is(err, compute.ErrInstanceNotRunning):
		b.Reason("the local instance is not running").
			Recovery(notRunning).
			Blame(crex.BlameUser)
	case errors.Is(err, compute.ErrInstanceRunning):
		b.Reason("the local instance is already running").
			Recovery("Run 'crux local restart' to restart it.").
			Blame(crex.BlameUser)
	case errors.Is(err, compute.ErrInstanceExists):
		b.Reason("the local instance already exists").
			Recovery("Run 'crux local start' to use the existing instance, or 'crux local reset' to create it again.").
			Blame(crex.BlameUser)
	case errors.Is(err, client.ErrUnsupportedAgentVersion), errors.Is(err, authority.ErrInstanceNotEnrolled), errors.Is(err, agent.ErrNotEnrolled):
		b.Recovery("Run 'crux local reset' to create the local instance again.")
	case errors.Is(err, agent.ErrEndpointNotFound):
		b.Recovery("Run 'crux local reset' to update the local instance.")
	}
	return b.Err()
}

// Downloads the default machine image if needed and creates the local
// instance from it, which also starts it, then waits until crux has enrolled
// its agent.
//
// fail turns provider errors into the user error of the calling command.
func createLocal(ctx context.Context, p compute.Provider, fail func(error) error) error {
	imagePath, err := ensureMachineImage(ctx, defaultRegistry)
	if err != nil {
		return fail(err)
	}
	f, err := os.Open(imagePath)
	if err != nil {
		return crex.From(crex.Explain(err)).
			Description("failed to access machine image").
			Reason("the machine image at %s could not be read", imagePath).
			Recovery("Run the command again to download the machine image.").
			Err()
	}
	defer f.Close()
	imageID, err := p.ImportMachineImage(ctx, f)
	if err != nil {
		return fail(err)
	}
	if err := createInstance(ctx, p, imageID, compute.DefaultLocalInstanceID()); err != nil {
		return fail(err)
	}
	return nil
}
