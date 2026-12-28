package main

import (
	"context"
	"log/slog"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest"
	"github.com/cruciblehq/crux/reference"
	"github.com/cruciblehq/crux/registry"
	"github.com/cruciblehq/crux/registry/cache"
)

// Description of errors from removing entries from the cache.
const descRemoveCacheEntries = "cannot remove cache entries"

// Represents the 'crux cache remove' command.
//
// Removes the given references' entries.
type CacheRemoveCmd struct {
	Type       string   `arg:"" help:"Resource type (machine, runtime, service, interface, template, widget, or blueprint)."`
	References []string `arg:"" help:"References to remove (e.g., namespace/resource 1.0.0)."`
}

// Executes the cache remove command.
func (c *CacheRemoveCmd) Run(ctx context.Context) error {
	localCache, err := cache.Open(registryDir())
	if err != nil {
		return crex.From(err).
			Description(descRemoveCacheEntries).
			Err()
	}
	defer localCache.Close()

	slog.InfoContext(ctx, "removing cache entries...")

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

	slog.InfoContext(ctx, "cache entries removed")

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
