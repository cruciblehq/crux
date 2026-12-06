package cli

import (
	"context"
	"log/slog"

	"github.com/cruciblehq/crux/compute"
	"github.com/cruciblehq/spec/agent"
	"github.com/cruciblehq/utils-go/crex"
)

// Description of errors from the undeploy command.
const descUndeploy = "cannot undeploy"

// Represents the 'crux undeploy' command.
type UndeployCmd struct {
	Provider string `arg:"" help:"Provider to remove the deployment from, such as 'local'."`
}

// Removes the deployment of the project in the directory set by -C from the
// provider.
//
// Every version of the blueprint named after the project is stopped and
// removed. A service deployed on its own is a blueprint named after the
// service, so it is removed the same way.
func (c *UndeployCmd) Run(ctx context.Context) error {
	return crex.From(blameUserForRefusal(c.undeploy(ctx))).
		Description(descUndeploy).
		Err()
}

// Performs the removal for [UndeployCmd.Run], which describes any error it
// returns.
func (c *UndeployCmd) undeploy(ctx context.Context) error {
	man, err := readProjectManifest()
	if err != nil {
		return err
	}
	if !man.Resource.Type.Deployable() {
		return crex.Fail(nil).
			Reason("a %s cannot be deployed", man.Resource.Type).
			Recovery("Undeploy a blueprint or a service.").
			Blame(crex.BlameUser).
			Err()
	}
	if err := checkProvider(c.Provider); err != nil {
		return err
	}

	provider, err := compute.ProviderFor(compute.ProviderName(c.Provider))
	if err != nil {
		return err
	}
	a, err := provider.ConnectInstance(ctx, compute.DefaultLocalInstanceID())
	if err != nil {
		return localError(err, descUndeploy, "Run 'crux local start' to start the local environment first.")
	}
	defer a.Close()

	name := man.Resource.Name
	slog.Info("undeploying...",
		"blueprint", name,
		"provider", c.Provider,
	)
	if err := undeployFrom(ctx, a, name); err != nil {
		return err
	}
	slog.Info("undeployed", "blueprint", name)
	return nil
}

// Stops and removes every version of the blueprint named name on the instance
// of a.
//
// Fails with [agent.ErrBlueprintNotFound] when the instance has no version of
// it.
func undeployFrom(ctx context.Context, a agent.Agent, name string) error {
	removed, err := removeBlueprints(ctx, a, name)
	if err != nil {
		return err
	}
	if removed == 0 {
		return crex.Fail(agent.ErrBlueprintNotFound).
			Reason("blueprint %q is not deployed", name).
			Blame(crex.BlameUser).
			Err()
	}
	return nil
}
