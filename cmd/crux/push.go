package main

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/registry"
	"github.com/cruciblehq/crux/resource"
)

// Description of errors from pushing a bundle.
const descPushBundle = "failed to push bundle"

// Represents the 'crux push' command.
type PushCmd struct {
	Registry string `help:"Registry to push to (default: the one set with 'crux registry use')."`
}

// Executes the push command.
func (c *PushCmd) Run(ctx context.Context) error {
	src, err := openRegistrySource(c.Registry)
	if err != nil {
		return crex.From(err).
			Description(descPushBundle).
			Err()
	}

	slog.InfoContext(ctx, "pushing bundle...", "registry", src.Registry())

	man, err := readProjectManifest()
	if err != nil {
		return err
	}

	path := resource.BundlePath(rootCmd.Context)
	archive, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return crex.From(err).
			Description(descPushBundle).
			Reason("there is no bundle at %s", path).
			Recovery("Run 'crux build' first.").
			Blame(crex.BlameUser).
			Err()
	}
	if err != nil {
		return crex.From(crex.Explain(err)).
			Description(descPushBundle).
			Err()
	}
	defer archive.Close()

	if err := resource.Push(ctx, src, *man, archive); err != nil {
		return pushError(err)
	}

	slog.InfoContext(ctx, "bundle pushed")

	return nil
}

// Wraps err, a failure to push the bundle, with a description.
//
// Everything the push sends comes from the project, so a refusal of the
// registry, and a name or version the push rejects, are the user's fault.
// Refusals that the manifest can fix get a recovery that says how.
func pushError(err error) error {
	b := crex.From(blameUserForRefusal(err)).Description(descPushBundle)
	switch {
	case errors.Is(err, registry.ErrReleaseExists):
		b.Recovery("Raise resource.version in crucible.yaml, then run 'crux build' and 'crux push' again.")
	case errors.Is(err, registry.ErrReleaseSuperseded):
		b.Recovery("Set resource.version in crucible.yaml above the highest public release with the same major and minor, then run 'crux build' and 'crux push' again.")
	case errors.Is(err, registry.ErrNamespaceNotFound):
		b.Recovery("Create the namespace on the registry, then try again.")
	case errors.Is(err, registry.ErrInvalidIdentifier):
		b.Recovery("Write resource.name in crucible.yaml as namespace/resource, then try again.").
			Blame(crex.BlameUser)
	case errors.Is(err, registry.ErrInvalidVersion):
		b.Recovery("Fix resource.version in crucible.yaml, then try again.").
			Blame(crex.BlameUser)
	}
	return b.Err()
}
