package main

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"strings"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/reference"
	"github.com/cruciblehq/crux/registry"
)

// Description of errors from removing a release from a registry.
const descRemoveRelease = "cannot remove release"

// Represents the 'crux unpush' command.
//
// Removes a private release from a registry, and its entries from the local
// cache, so the version can be pushed again. In a resource's folder, the
// version alone names the release, since the folder's manifest names the
// resource. Anywhere else, the release is named by its resource and version.
// The version is always exact, so one command never removes more than one
// release.
type UnpushCmd struct {
	Registry string   `help:"Registry to remove the release from (default: the one set with 'crux registry use')."`
	Release  []string `arg:"" help:"Release to remove: the resource (e.g., crucible/postgres 0.1.0) or just the version (e.g., 0.1.0)."`
}

// Executes the unpush command.
//
// The release is the user's argument, so a release that does not parse, one
// that names no exact version, and the registry's refusal, are the user's fault.
func (c *UnpushCmd) Run(ctx context.Context) error {
	src, err := openRegistrySource(c.Registry)
	if err != nil {
		return crex.From(err).
			Description(descRemoveRelease).
			Err()
	}

	ref, err := c.release(src)
	if err != nil {
		return err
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

// Returns the release the command's arguments name.
//
// A single argument is a version of the resource in the current folder.
// Otherwise the arguments are the resource and its version. They need no type,
// since the registry knows the resource's type.
func (c *UnpushCmd) release(src registry.Source) (*reference.Reference, error) {
	if len(c.Release) == 1 {
		return folderRelease(src, c.Release[0])
	}
	ref, err := src.Parse("", strings.Join(c.Release, " "))
	if err != nil {
		return nil, crex.From(err).
			Description(descRemoveRelease).
			Recovery("Write the release as 'namespace/resource version', or give only its version while in the resource's folder.").
			Blame(crex.BlameUser).
			Err()
	}
	return ref, nil
}

// Returns the release with the given version of the resource whose manifest
// is in the current folder, in the source's registry.
//
// A folder without a manifest means the user meant to name the resource but
// gave only a version.
func folderRelease(src registry.Source, version string) (*reference.Reference, error) {
	man, err := readProjectManifest()
	if errors.Is(err, fs.ErrNotExist) {
		return nil, crex.From(err).
			Description(descRemoveRelease).
			Recovery("Name the resource with the version, as in 'crucible/postgres 0.1.0', or run this command in the resource's folder.").
			Err()
	}
	if err != nil {
		return nil, err
	}
	ref, err := src.ReleaseReference(man.Resource.Name, string(man.Resource.Type), version)
	if err != nil {
		return nil, crex.From(err).
			Description(descRemoveRelease).
			Recovery("Give the release's exact version, such as '0.1.0'.").
			Blame(crex.BlameUser).
			Err()
	}
	return ref, nil
}

// Wraps err, a failure to remove the release, with a description.
//
// A release that is not valid, or whose resource does not exist, is the
// user's fault, and gets a recovery that says how to name one.
func unpushError(err error) error {
	b := crex.From(blameUserForRefusal(err)).Description(descRemoveRelease)
	switch {
	case errors.Is(err, registry.ErrInvalidRelease):
		b.Recovery("Name the release with its exact version, such as 'crucible/postgres 0.1.0'.").
			Blame(crex.BlameUser)
	case errors.Is(err, registry.ErrReleaseNotFound):
		b.Recovery("Check the resource's name, then try again.").
			Blame(crex.BlameUser)
	}
	return b.Err()
}
