package containerd

import (
	"cmp"
	"log/slog"
	"slices"
	"time"

	"github.com/cruciblehq/crux/manifest"
	"github.com/cruciblehq/crux/reference"
	"github.com/cruciblehq/crux/registry/cache"
	"github.com/cruciblehq/crux/xos"
)

// Limits of the package cache.
const (
	cacheHighWatermark = 0.85             // Disk usage at which unused cache entries start to be removed.
	cacheLowWatermark  = 0.80             // Disk usage at which their removal stops.
	cacheMinAge        = 10 * time.Minute // Time since its last use before an entry may be removed.
)

// Description and recovery of the failures of trimming the package cache.
const (
	descTrimCache = "cannot trim the package cache"
	recoveryCache = "cruxd trims the cache again the next time it imports a package or creates a blueprint. If it keeps failing, check that the cache directory can be read and written."
)

// Removes unused entries from the package cache, least recently used first,
// while the disk holding it is above [cacheHighWatermark], until it is below
// [cacheLowWatermark].
//
// An entry is used when a blueprint on the instance names its digest, or when
// it was stored or extracted within [cacheMinAge], which covers a package
// imported for a blueprint about to be created. Failures are logged and not
// returned, since the cache only saves downloads.
func (a *Agent) trimCache() {
	usage, err := xos.DiskUsage(a.cacheDir)
	if err != nil {
		logFailure(descTrimCache, recoveryCache, err)
		return
	}
	if usage < cacheHighWatermark {
		return
	}
	entries, err := a.cache.List()
	if err != nil {
		logFailure(descTrimCache, recoveryCache, err)
		return
	}
	for _, e := range a.unusedEntries(entries, time.Now()) {
		if usage < cacheLowWatermark {
			return
		}
		if err := a.cache.Delete(e.Digest); err != nil {
			logFailure("cannot remove a package from the cache", recoveryCache, err, "digest", e.Digest)
			continue
		}
		slog.Info("unused package removed from the cache",
			"digest", e.Digest,
			"reference", e.Reference,
		)
		if usage, err = xos.DiskUsage(a.cacheDir); err != nil {
			logFailure(descTrimCache, recoveryCache, err)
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

// Returns the digests of the packages that the services of the blueprints on
// the instance name.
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
