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
	Start   LocalStartCmd   `cmd:"" help:"Provision and start the local environment."`
	Stop    LocalStopCmd    `cmd:"" help:"Stop the local environment."`
	Restart LocalRestartCmd `cmd:"" help:"Stop and restart the local environment."`
	Reset   LocalResetCmd   `cmd:"" help:"Destroy and recreate the local environment from scratch."`
	Destroy LocalDestroyCmd `cmd:"" help:"Destroy the local environment and all its data."`
	Status  LocalStatusCmd  `cmd:"" help:"Show local environment status."`
	Exec    LocalExecCmd    `cmd:"" help:"Run a command inside the local environment."`
}

// Maps the instance lifecycle errors of the provider to user errors.
//
// description says what failed. notRunning is the recovery offered when the
// environment is not running, because the right next step depends on the
// command. Other errors are returned unchanged.
func localError(err error, description, notRunning string) error {
	switch {
	case errors.Is(err, compute.ErrInstanceNotProvisioned):
		return crex.UserError(description, "the local environment has not been provisioned").
			Recovery("Run 'crux local start' to provision the local environment first.").
			Reclassify(err)
	case errors.Is(err, compute.ErrInstanceNotRunning):
		return crex.UserError(description, "the local environment is not running").
			Recovery(notRunning).
			Reclassify(err)
	case errors.Is(err, compute.ErrInstanceAlreadyProvisioned):
		return crex.UserError(description, "the local environment is already provisioned").
			Recovery("Run 'crux local start' to use the existing environment, or 'crux local reset' to recreate it.").
			Reclassify(err)
	default:
		return err
	}
}

// Downloads the default machine image if needed and provisions the local
// instance from it.
//
// fail turns provider errors into the user error of the calling command.
func provisionLocal(ctx context.Context, p compute.Provider, fail func(error) error) error {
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
	imageID, err := p.UploadImage(ctx, f)
	if err != nil {
		return fail(err)
	}
	if _, err := p.Provision(ctx, imageID, compute.ProvisionOptions{}); err != nil {
		return fail(err)
	}
	return nil
}
