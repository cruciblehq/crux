package main

import (
	"context"
	"log/slog"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/registry/cache"
)

// Represents the 'crux cache clear' command.
type CacheClearCmd struct {
}

// Executes the cache clear command.
func (c *CacheClearCmd) Run(ctx context.Context) error {
	const description = "failed to clear cache"

	slog.InfoContext(ctx, "clearing cache...")

	localCache, err := cache.Open(registryDir())
	if err != nil {
		return crex.From(err).
			Description(description).
			Err()
	}
	defer localCache.Close()

	if err := localCache.Clear(); err != nil {
		return crex.From(err).
			Description(description).
			Err()
	}

	slog.InfoContext(ctx, "cache cleared")

	return nil
}
