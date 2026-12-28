package main

import (
	"context"
	"log/slog"

	"github.com/cruciblehq/crux/compute"
)

// Represents the 'crux local remove' command.
type LocalRemoveCmd struct{}

// Removes the local instance and all its data.
func (c *LocalRemoveCmd) Run(ctx context.Context) error {
	slog.InfoContext(ctx, "removing local instance...")

	p, err := providerFor(compute.Local)
	if err != nil {
		return localRemoveError(err)
	}
	name := compute.DefaultLocalInstanceID()

	state, err := p.ReadInstanceState(ctx, name)
	if err != nil {
		return localRemoveError(err)
	}
	if state == compute.StateNotCreated {
		return localRemoveError(compute.ErrInstanceNotFound)
	}

	if err := p.RemoveInstance(ctx, name); err != nil {
		return localRemoveError(err)
	}
	auth, err := openAuthority()
	if err != nil {
		return localRemoveError(err)
	}
	if err := removeInstanceRecord(auth, name); err != nil {
		return localRemoveError(err)
	}

	slog.InfoContext(ctx, "local instance removed")
	return nil
}

// Classifies an error of 'remove' ([localError]).
func localRemoveError(err error) error {
	return localError(err, "cannot remove local instance", "Run 'crux local start' to start the local instance first.")
}
