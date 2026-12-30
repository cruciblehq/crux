package main

import (
	"context"
	"log/slog"

	"github.com/cruciblehq/crux/compute"
)

// Represents the 'crux local delete' command.
type LocalDeleteCmd struct{}

// Deletes the local instance and all its data.
func (c *LocalDeleteCmd) Run(ctx context.Context) error {
	slog.InfoContext(ctx, "deleting local instance...")

	p, err := providerFor(compute.Local)
	if err != nil {
		return localDeleteError(err)
	}
	name := compute.DefaultLocalInstanceID()

	state, err := p.ReadInstanceState(ctx, name)
	if err != nil {
		return localDeleteError(err)
	}
	if state == compute.StateNotCreated {
		return localDeleteError(compute.ErrInstanceNotFound)
	}

	if err := p.DeleteInstance(ctx, name); err != nil {
		return localDeleteError(err)
	}
	auth, err := openAuthority()
	if err != nil {
		return localDeleteError(err)
	}
	if err := deleteInstanceRecord(auth, name); err != nil {
		return localDeleteError(err)
	}

	slog.InfoContext(ctx, "local instance deleted")
	return nil
}

// Classifies an error of 'delete' ([localError]).
func localDeleteError(err error) error {
	return localError(err, "failed to delete local instance", "Run 'crux local start' to start the local instance first.")
}
