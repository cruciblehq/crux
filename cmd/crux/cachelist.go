package main

import (
	"context"
	"fmt"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/dirs"
	"github.com/cruciblehq/crux/registry/cache"
)

// Represents the 'crux cache list' command.
type CacheListCmd struct{}

// Executes the cache list command.
//
// Prints the digest of each cached archive, followed by the reference it was
// stored for when known.
func (c *CacheListCmd) Run(_ context.Context) error {
	const description = "cannot list cache entries"

	localCache, err := cache.Open(dirs.Registry())
	if err != nil {
		return crex.From(err).
			Description(description).
			Err()
	}
	defer localCache.Close()

	entries, err := localCache.List()
	if err != nil {
		return crex.From(err).
			Description(description).
			Err()
	}

	for _, entry := range entries {
		fmt.Printf("%s %s\n", entry.Digest, entry.Reference)
	}

	return nil
}
