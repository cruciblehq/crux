package cli

import (
	"context"
	"errors"
	"os"

	"github.com/cruciblehq/crux/cmd/crux/internal"
	"github.com/cruciblehq/crux/compute"
	"github.com/cruciblehq/utils-go/crex"
)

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

// Maps the instance lifecycle errors of the provider to user errors.
//
// description says what failed. notStarted is the recovery offered when the
// instance is not started, because the right next step depends on the
// command. Other errors are returned unchanged. Commands that read the state
// first pass a lifecycle sentinel as err to reject requests that make no sense.
func localError(err error, description, notStarted string) error {
	switch {
	case errors.Is(err, compute.ErrInstanceNotFound):
		return crex.UserError(description, "there is no local instance").
			Recovery("Run 'crux local start' to create the local instance first.").
			Reclassify(err)
	case errors.Is(err, compute.ErrInstanceNotStarted):
		return crex.UserError(description, "the local instance is not started").
			Recovery(notStarted).
			Reclassify(err)
	case errors.Is(err, compute.ErrInstanceStarted):
		return crex.UserError(description, "the local instance is already started").
			Recovery("Run 'crux local restart' to restart it.").
			Reclassify(err)
	case errors.Is(err, compute.ErrInstanceExists):
		return crex.UserError(description, "the local instance already exists").
			Recovery("Run 'crux local start' to use the existing instance, or 'crux local reset' to create it again.").
			Reclassify(err)
	default:
		return err
	}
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
		return crex.SystemError("cannot access machine image", "the machine image file is missing or unreadable").
			Recovery("Run the command again to download the machine image.").
			Cause(err).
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
