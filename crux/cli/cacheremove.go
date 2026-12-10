package cli

import (
	"context"
	"log/slog"

	"github.com/cruciblehq/crux/crux/dirs"
	"github.com/cruciblehq/crux/spec/manifest"
	"github.com/cruciblehq/crux/spec/reference"
	"github.com/cruciblehq/crux/spec/registry"
	"github.com/cruciblehq/crux/spec/registry/cache"
	"github.com/cruciblehq/crux/utils/crex"
)

const descRemoveCacheEntries = "cannot remove cache entries"

// Represents the 'crux cache remove' command.
//
// Removes the entries of the given references.
type CacheRemoveCmd struct {
	Type       string   `arg:"" help:"Resource type (machine, runtime, service, interface, template, widget, or blueprint)."`
	References []string `arg:"" help:"References to remove (e.g., namespace/resource 1.0.0)."`
}

// Executes the cache remove command.
func (c *CacheRemoveCmd) Run(_ context.Context) error {
	localCache, err := cache.Open(dirs.Registry())
	if err != nil {
		return crex.From(err).
			Description(descRemoveCacheEntries).
			Err()
	}
	defer localCache.Close()

	slog.Info("removing cache entries...")

	resType, err := manifest.ParseResourceType(c.Type)
	if err != nil {
		return crex.From(err).
			Description(descRemoveCacheEntries).
			Recovery("Use a resource type such as 'widget' or 'service'.").
			Blame(crex.BlameUser).
			Err()
	}

	for _, refStr := range c.References {
		if err := removeReference(localCache, resType, refStr); err != nil {
			return crex.From(err).
				Description(descRemoveCacheEntries).
				Err()
		}
	}

	slog.Info("cache entries removed")

	return nil
}

// Removes the cache entries of every version, from any registry, that the
// reference describes ([registry.Cached]).
func removeReference(c *cache.Cache, resType manifest.ResourceType, refStr string) error {
	ref, err := reference.Parse(refStr, string(resType))
	if err != nil {
		return crex.From(err).
			Recovery("Write the reference as 'namespace/resource version'.").
			Blame(crex.BlameUser).
			Err()
	}
	entries, err := registry.Cached(c, ref)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if err := c.Delete(e.Digest); err != nil {
			return err
		}
	}
	return nil
}
