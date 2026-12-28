package main

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest"
	"github.com/cruciblehq/crux/registry"
)

// Description of errors from removing a release from a registry.
const descRemoveRelease = "cannot remove release"

// Represents the 'crux unpush' command.
//
// Removes a private release from a registry, and its entries from the local
// cache, so the version can be pushed again.
type UnpushCmd struct {
	Registry  string   `help:"Registry to remove the release from (default: the one set with 'crux registry use')."`
	Type      string   `arg:"" help:"Resource type (e.g., machine, service)."`
	Reference []string `arg:"" help:"Release to remove, with its exact version (e.g., crucible/postgres 0.1.0)."`
}

// Executes the unpush command.
//
// The type and the reference are the user's arguments, so a type or a
// reference that does not parse, a reference that names no exact version,
// and the registry's refusal, are the user's fault.
func (c *UnpushCmd) Run(ctx context.Context) error {
	resType, err := manifest.ParseResourceType(c.Type)
	if err != nil {
		return crex.From(err).
			Description(descRemoveRelease).
			Recovery("Use a resource type such as 'service' or 'machine'.").
			Blame(crex.BlameUser).
			Err()
	}

	src, err := openRegistrySource(c.Registry)
	if err != nil {
		return crex.From(err).
			Description(descRemoveRelease).
			Err()
	}

	raw := strings.Join(c.Reference, " ")
	ref, err := src.Parse(string(resType), raw)
	if err != nil {
		return crex.From(err).
			Description(descRemoveRelease).
			Recovery("Write the reference as 'namespace/resource version'.").
			Blame(crex.BlameUser).
			Err()
	}

	slog.InfoContext(ctx, "removing release...",
		"reference", ref,
		"registry", src.Registry(),
	)
	if err := src.RemoveRelease(ctx, ref); err != nil {
		return unpushError(err)
	}
	slog.InfoContext(ctx, "release removed", "reference", ref)
	return nil
}

// Wraps err, a failure to remove the release, with a description.
//
// A release that is not valid is the user's fault, and gets a recovery that
// says how to name one.
func unpushError(err error) error {
	b := crex.From(blameUserForRefusal(err)).Description(descRemoveRelease)
	if errors.Is(err, registry.ErrInvalidRelease) {
		b.Recovery("Name the release with its exact version, such as 'crucible/postgres 0.1.0'.").
			Blame(crex.BlameUser)
	}
	return b.Err()
}
