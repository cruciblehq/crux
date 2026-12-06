package cli

import (
	"context"
	"errors"
	"os"

	"github.com/cruciblehq/crux/cmd/crux/internal"
	"github.com/cruciblehq/crux/compute"
	"github.com/cruciblehq/spec/agent"
	"github.com/cruciblehq/utils-go/crex"
)

// Recovery from a local instance that runs a version of Crucible crux does not
// work with.
const recoveryUpdateLocal = "Run 'crux local reset' to update the local instance."

// Manages the local Crucible environment: the local instance that 'crux
// deploy local' deploys to.
type LocalCmd struct {
	Start   LocalStartCmd   `cmd:"" help:"Create the local instance if needed and start it."`
	Stop    LocalStopCmd    `cmd:"" help:"Stop the local instance."`
	Restart LocalRestartCmd `cmd:"" help:"Stop the local instance if it is started, then start it."`
	Reset   LocalResetCmd   `cmd:"" help:"Remove and create the local instance from scratch."`
	Remove  LocalRemoveCmd  `cmd:"" help:"Remove the local instance and all its data."`
	State   LocalStateCmd   `cmd:"" help:"Show the state of the local instance."`
	Exec    LocalExecCmd    `cmd:"" help:"Run a command inside the local instance."`
}

// Wraps err, a failure of a command on the local instance, with description
// and, for the common failures, a reason and a recovery.
//
// A request that the state of the instance rules out is the user's fault, since
// the user asked for it. notStarted is the recovery offered when the instance
// is not started, because the right next step depends on the command. Commands
// that read the state first pass a lifecycle sentinel as err to reject requests
// that make no sense.
func localError(err error, description, notStarted string) error {
	b := crex.From(blameUserForRefusal(err)).Description(description)
	switch {
	case errors.Is(err, compute.ErrInstanceNotFound):
		b.Reason("there is no local instance").
			Recovery("Run 'crux local start' to create the local instance first.").
			Blame(crex.BlameUser)
	case errors.Is(err, compute.ErrInstanceNotStarted):
		b.Reason("the local instance is not started").
			Recovery(notStarted).
			Blame(crex.BlameUser)
	case errors.Is(err, compute.ErrInstanceStarted):
		b.Reason("the local instance is already started").
			Recovery("Run 'crux local restart' to restart it.").
			Blame(crex.BlameUser)
	case errors.Is(err, compute.ErrInstanceExists):
		b.Reason("the local instance already exists").
			Recovery("Run 'crux local start' to use the existing instance, or 'crux local reset' to create it again.").
			Blame(crex.BlameUser)
	case errors.Is(err, compute.ErrUnsupportedAgentVersion), errors.Is(err, compute.ErrInstanceNotEnrolled):
		b.Recovery("Run 'crux local reset' to create the local instance again.")
	case errors.Is(err, agent.ErrEndpointNotFound):
		b.Recovery(recoveryUpdateLocal)
	}
	return b.Err()
}

// Downloads the default machine image if needed and creates the local
// instance from it, which also starts it.
//
// fail turns provider errors into the user error of the calling command.
func createLocal(ctx context.Context, p compute.Provider, fail func(error) error) error {
	imagePath, err := compute.EnsureMachineImage(ctx, internal.DefaultRegistry)
	if err != nil {
		return fail(err)
	}
	f, err := os.Open(imagePath)
	if err != nil {
		return crex.From(crex.Explain(err)).
			Description("cannot access machine image").
			Reason("the machine image at %s could not be read", imagePath).
			Recovery("Run the command again to download the machine image.").
			Err()
	}
	defer f.Close()
	imageID, err := p.ImportMachineImage(ctx, f)
	if err != nil {
		return fail(err)
	}
	if _, err := p.CreateInstance(ctx, imageID, compute.InstanceInfo{}); err != nil {
		return fail(err)
	}
	return nil
}
