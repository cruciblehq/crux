package main

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest"
	"github.com/cruciblehq/crux/reference"
	"github.com/cruciblehq/crux/registry"
)

// Description of errors from pulling a resource.
const descPullResource = "cannot pull resource"

// Represents the 'crux pull' command.
type PullCmd struct {
	Registry  string   `help:"Registry to pull from (default: Crucible's official Hub or the one set with 'crux registry use')."`
	Type      string   `arg:"" help:"Resource type (e.g., widget, service)."`
	Reference []string `arg:"" help:"Resource reference (e.g., crucible/login 1.0.0)."`
}

// Executes the pull command.
//
// The type and the reference are the user's arguments, so a type or a reference
// that does not parse, and the registry's refusal, are the user's fault.
func (c *PullCmd) Run(ctx context.Context) error {
	src, ref, err := c.resolve()
	if err != nil {
		return err
	}
	result, err := src.Pull(ctx, ref)
	if err != nil {
		return pullError(err)
	}
	slog.InfoContext(ctx, "resource pulled",
		"reference", result.Reference,
		"size", result.Size,
	)
	return nil
}

// Opens the command's registry, and parses the command's reference for it
// with the command's type.
func (c *PullCmd) resolve() (registry.Source, *reference.Reference, error) {
	resType, err := manifest.ParseResourceType(c.Type)
	if err != nil {
		return registry.Source{}, nil, crex.From(err).
			Description(descPullResource).
			Recovery("Use a resource type such as 'widget' or 'service'.").
			Blame(crex.BlameUser).
			Err()
	}
	src, err := openRegistrySource(c.Registry)
	if err != nil {
		return registry.Source{}, nil, crex.From(err).
			Description(descPullResource).
			Err()
	}
	raw := strings.Join(c.Reference, " ")
	slog.Info("pulling resource...",
		"reference", raw,
		"registry", src.Registry(),
	)
	ref, err := src.Parse(string(resType), raw)
	if err != nil {
		return registry.Source{}, nil, crex.From(err).
			Description(descPullResource).
			Recovery("Write the reference as 'namespace/resource version'.").
			Blame(crex.BlameUser).
			Err()
	}
	return src, ref, nil
}

// Wraps err, a failure to pull the resource, with a description.
//
// The reference is one of the user's arguments, so a release the registry does
// not have, and the registry's refusal, are the user's fault.
func pullError(err error) error {
	if errors.Is(err, registry.ErrReleaseNotFound) {
		return crex.From(err).
			Description(descPullResource).
			Recovery("Check the reference and its version, then try again.").
			Blame(crex.BlameUser).
			Err()
	}
	return crex.From(blameUserForRefusal(err)).
		Description(descPullResource).
		Err()
}
