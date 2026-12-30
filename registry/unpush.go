package registry

import (
	"context"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/reference"
	"github.com/cruciblehq/crux/registry/cache"
)

// Deletes the release ref names from the registry, and its entries from the
// local cache, undoing [Source.Push].
//
// ref comes from [Source.Parse] or [Source.ReleaseReference] and must name one
// exact version. The resource must exist, and have the reference's type when
// the reference expects one, before anything is deleted. The cache entries go
// too, so the version can be pushed again and pulled anew. The registry refuses
// to delete a public release. Fails with [ErrInvalidRelease] when ref does not
// name one version of a resource in a registry, and [ErrReleaseNotFound] when
// the resource does not exist or has another type.
func (s Source) Unpush(ctx context.Context, ref *reference.Reference) error {
	version, ok := ref.Version().ExactVersion()
	if ref.IsLocal() || !ok {
		return crex.Newf(ErrInvalidRelease, "%q does not name one version of a resource in a registry", ref)
	}

	client, err := NewClient(ref.Registry(), s.credentials, nil)
	if err != nil {
		return err
	}
	if err := checkResourceType(ctx, client, ref); err != nil {
		return err
	}
	if err := client.DeleteRelease(ctx, ref.Namespace(), ref.Name(), version.String()); err != nil {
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
