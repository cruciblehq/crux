package containerd

import (
	"cmp"
	"context"
	"log/slog"
	"slices"
	"time"

	"github.com/cruciblehq/crux/manifest"
	"github.com/cruciblehq/crux/reference"
	"github.com/cruciblehq/crux/registry/cache"
	"github.com/cruciblehq/crux/xos"
)

// The bundle cache's limits.
const (
	cacheHighWatermark = 0.85             // Disk usage at which unused cache entries start to be deleted.
	cacheLowWatermark  = 0.80             // Disk usage at which their deletion stops.
	cacheMinAge        = 10 * time.Minute // Time since its last use before an entry may be deleted.
)

// Description and recovery of the failures of trimming the bundle cache.
const (
	descTrimCache = "failed to trim the bundle cache"
)

// Deletes unused entries from the bundle cache, least recently used first,
// while the disk holding it is above [cacheHighWatermark], until it is below
// [cacheLowWatermark].
//
// An entry is used when a blueprint on the instance names its digest, or when
// it was stored or extracted within [cacheMinAge], which covers a bundle
// imported for a blueprint about to be created. Failures are logged at debug
// level and not returned, since the cache only saves downloads and the next
// trim tries again.
func (a *Agent) trimCache(ctx context.Context) {
	usage, err := xos.DiskUsage(a.cacheDir)
	if err != nil {
		logHandledFailure(ctx, descTrimCache, err)
		return
	}
	if usage < cacheHighWatermark {
		return
	}
	entries, err := a.cache.List()
	if err != nil {
		logHandledFailure(ctx, descTrimCache, err)
		return
	}
	for _, e := range a.unusedEntries(entries, time.Now()) {
		if usage < cacheLowWatermark {
			return
		}
		if err := a.cache.Delete(e.Digest); err != nil {
			logHandledFailure(ctx, "failed to delete a bundle from the cache", err, "digest", e.Digest)
			continue
		}
		slog.InfoContext(ctx, "unused bundle deleted from the cache",
			"digest", e.Digest,
			"reference", e.Reference,
		)
		if usage, err = xos.DiskUsage(a.cacheDir); err != nil {
			logHandledFailure(ctx, descTrimCache, err)
			return
		}
	}
}

// Returns the entries no blueprint names and none used within [cacheMinAge]
// before now, least recently used first.
func (a *Agent) unusedEntries(entries []*cache.Entry, now time.Time) []*cache.Entry {
	named := a.namedDigests()
	cutoff := now.Add(-cacheMinAge).Unix()
	var unused []*cache.Entry
	for _, e := range entries {
		if !named[e.Digest] && e.UsedAt <= cutoff {
			unused = append(unused, e)
		}
	}
	slices.SortFunc(unused, func(x, y *cache.Entry) int {
		return cmp.Compare(x.UsedAt, y.UsedAt)
	})
	return unused
}

// Returns the digests of the bundles that the services of the instance's
// blueprints name.
func (a *Agent) namedDigests() map[string]bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	named := make(map[string]bool)
	for _, b := range a.blueprints {
		for _, s := range b.info.Services {
			ref, err := reference.Parse(s.Ref, string(manifest.TypeService))
			if err != nil || ref.Digest() == nil {
				continue
			}
			named[ref.Digest().String()] = true
		}
	}
	return named
}
