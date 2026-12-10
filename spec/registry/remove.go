package registry

import (
	"context"

	"github.com/cruciblehq/crux/spec/reference"
	"github.com/cruciblehq/crux/spec/registry/cache"
	"github.com/cruciblehq/crux/utils/crex"
)

// Removes the release ref names from the registry, and its entries from the
// local cache.
//
// ref comes from [Source.Parse] and must name one exact version. The cache
// entries go too, so the version can be pushed again and pulled anew. The
// registry refuses to remove a public release. Returns an error wrapping
// [ErrInvalidRelease] when ref does not name one version of a resource in a
// registry.
func (s Source) RemoveRelease(ctx context.Context, ref *reference.Reference) error {
	version, ok := ref.Version().ExactVersion()
	if ref.IsLocal() || !ok {
		return crex.Newf(ErrInvalidRelease, "%q does not name one version of a resource in a registry", ref)
	}

	client, err := NewClient(ref.Registry(), s.credentials, nil)
	if err != nil {
		return err
	}
	if err := client.RemoveRelease(ctx, ref.Namespace(), ref.Name(), version.String()); err != nil {
		return err
	}
	return s.deleteCached(ref)
}

// Deletes the entries of the local cache that ref describes ([Cached]).
func (s Source) deleteCached(ref *reference.Reference) error {
	c, err := cache.Open(s.cache)
	if err != nil {
		return err
	}
	defer c.Close()
	entries, err := Cached(c, ref)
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
