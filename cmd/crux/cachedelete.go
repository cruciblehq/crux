package main

import (
	"context"
	"log/slog"
	"strings"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/reference"
	"github.com/cruciblehq/crux/registry"
	"github.com/cruciblehq/crux/registry/cache"
)

// Description of errors from deleting entries from the cache.
const descDeleteCacheEntries = "failed to delete cache entries"

// Represents the 'crux cache delete' command.
//
// Deletes the entries of the versions the reference describes.
type CacheDeleteCmd struct {
	Reference []string `arg:"" help:"Reference to delete, with a version or a range (e.g., crucible/postgres 0.1.0)."`
}

// Executes the cache delete command.
func (c *CacheDeleteCmd) Run(ctx context.Context) error {
	localCache, err := cache.Open(registryDir())
	if err != nil {
		return crex.From(err).
			Description(descDeleteCacheEntries).
			Err()
	}
	defer localCache.Close()

	slog.InfoContext(ctx, "deleting cache entries...")

	if err := deleteReference(localCache, strings.Join(c.Reference, " ")); err != nil {
		return crex.From(err).
			Description(descDeleteCacheEntries).
			Err()
	}

	slog.InfoContext(ctx, "cache entries deleted")

	return nil
}

// Deletes the cache entries of every version, from any registry, that the
// reference describes ([registry.Cached]).
//
// The reference needs no type, since the cache keeps entries by resource
// whatever their type.
func deleteReference(c *cache.Cache, refStr string) error {
	ref, err := reference.Parse(refStr, "")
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
