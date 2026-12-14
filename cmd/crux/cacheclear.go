package cli

import (
	"context"
	"log/slog"

	"github.com/cruciblehq/crux/crux/dirs"
	"github.com/cruciblehq/crux/spec/registry/cache"
	"github.com/cruciblehq/crux/utils/crex"
)

// Represents the 'crux cache clear' command.
type CacheClearCmd struct {
}

// Executes the cache clear command.
func (c *CacheClearCmd) Run(_ context.Context) error {
	const description = "cannot clear cache"

	slog.Info("clearing cache...")

	localCache, err := cache.Open(dirs.Registry())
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

	slog.Info("cache cleared")

	return nil
}
