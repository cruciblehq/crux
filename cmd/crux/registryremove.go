package main

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"

	"github.com/cruciblehq/crux/crex"
)

// Represents the 'crux registry remove' command.
type RegistryRemoveCmd struct {
	Name string `arg:"" help:"Name of the registry to remove."`
}

// Removes a registry and its credential.
//
// The built-in registry cannot be removed, so only its credential is deleted.
func (c *RegistryRemoveCmd) Run(ctx context.Context) error {
	cfg, err := loadRegistryConfig()
	if err != nil {
		return err
	}
	if _, ok := cfg.find(c.Name); !ok {
		return unknownRegistryError(c.Name)
	}

	if err := os.Remove(registryCredentialPath(c.Name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return crex.From(crex.Explain(err)).
			Description("failed to remove credential").
			Reason("the credential of registry %q could not be removed", c.Name).
			Err()
	}

	cfg.remove(c.Name)
	if err := cfg.save(); err != nil {
		return err
	}

	slog.InfoContext(ctx, "registry removed", "name", c.Name)
	return nil
}
