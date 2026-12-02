package cli

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/cruciblehq/spec/manifest"
	"github.com/cruciblehq/spec/registry"
	"github.com/cruciblehq/utils-go/crex"
)

// Represents the 'crux pull' command.
type PullCmd struct {
	Registry  string   `help:"Registry to pull from (default: Crucible's official Hub or the one set with 'crux registry use')."`
	Type      string   `arg:"" help:"Resource type (e.g., widget, service)."`
	Reference []string `arg:"" help:"Resource reference (e.g., crucible/login 1.0.0)."`
}

// Executes the pull command.
func (c *PullCmd) Run(ctx context.Context) error {
	resType, err := manifest.ParseResourceType(c.Type)
	if err != nil {
		return crex.UserError("invalid resource type", c.Type).
			Recovery("Use a valid resource type such as 'widget' or 'service'.").
			Err()
	}

	src, err := openRegistrySource(c.Registry)
	if err != nil {
		return err
	}

	raw := strings.Join(c.Reference, " ")

	slog.Info("pulling resource...",
		"reference", raw,
		"registry", src.Registry(),
	)

	ref, err := src.Parse(string(resType), raw)
	if err != nil {
		return crex.UserError("invalid resource reference", raw).
			Recovery("Use a valid reference.").
			Cause(err).
			Err()
	}

	result, err := src.Pull(ctx, ref)
	if err != nil {
		return pullError(err, raw)
	}

	slog.Info("resource pulled",
		"reference", result.Reference,
		"size", result.Size,
	)

	return nil
}

// Maps a failure to pull the resource referenced by raw to a user error.
//
// Failures of the registry, the network, or the cache arrive already
// classified and are returned as they are.
func pullError(err error, raw string) error {
	if errors.Is(err, registry.ErrReleaseNotFound) || errors.Is(err, registry.ErrInvalidResourceType) {
		return crex.UserError("resource not found", raw).
			Recovery("Check the resource reference and version, then try again.").
			Reclassify(err)
	}
	return err
}
