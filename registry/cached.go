package registry

import (
	"github.com/cruciblehq/crux/spec/reference"
	"github.com/cruciblehq/crux/spec/registry/cache"
)

// Returns the entries of c stored for a resource that ref describes.
//
// An entry matches when its reference names the same namespace and name as
// ref, and the same registry when ref names one, and its version satisfies
// the version constraint of ref. Entries for local files, and entries with
// no reference, never match.
func Cached(c *cache.Cache, ref *reference.Reference) ([]*cache.Entry, error) {
	entries, err := c.List()
	if err != nil {
		return nil, err
	}
	var matched []*cache.Entry
	for _, e := range entries {
		if cachedFor(e, ref) {
			matched = append(matched, e)
		}
	}
	return matched, nil
}

// Whether e was stored for a resource that ref describes ([Cached]).
func cachedFor(e *cache.Entry, ref *reference.Reference) bool {
	stored, err := reference.Parse(e.Reference, ref.Type())
	if err != nil || stored.IsLocal() || ref.IsLocal() {
		return false
	}
	if !ref.Registry().IsZero() && stored.Registry() != ref.Registry() {
		return false
	}
	if stored.Namespace() != ref.Namespace() || stored.Name() != ref.Name() {
		return false
	}
	v, ok := stored.Version().ExactVersion()
	if !ok {
		return false
	}
	matches, err := ref.Version().MatchesVersion(v)
	return err == nil && matches
}
