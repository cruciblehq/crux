package registry

import (
	"context"
	"errors"
	"log/slog"
	"os"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/reference"
	"github.com/cruciblehq/crux/registry/cache"
)

// Holds the output of a successful [Pull] call.
//
// Digest and Size always reflect the bundle's content, whether it was newly
// stored or already in the cache. Extracted remains valid until the cache
// entry is deleted.
type PullResult struct {
	Reference string // Reference frozen to the pulled bundle: version and digest for a registry, digest for a local file.
	Version   string // Version pulled; empty for a local file.
	Digest    string // The bundle's digest.
	Size      int64  // The bundle's size in bytes.
	Extracted string // Local directory holding the extracted bundle.
}

// Pulls the bundle ref names into c and extracts it.
//
// Returns pull result, including the reference, version, digest, size, and
// extracted directory. For a resource in a registry, client must not be nil.
// The release is resolved through the registry, applying the version constraint
// in ref. When ref is frozen, the release must hold the build with ref's digest.
// The bundle with that release's digest is used from c when present, and is
// downloaded and stored otherwise. For a local bundle, client is not used and
// may be nil. When ref is frozen and c holds its digest, the cached bundle is
// used. Otherwise the file is copied into c. A frozen ref whose release or file
// has another digest is refused with [cache.ErrInvalidArchive]. Fails with
// [ErrMissingClient] when ref names a resource in a registry and client is nil,
// and [ErrInvalidRelease] when the release it resolves is invalid.
func Pull(ctx context.Context, client *Client, c *cache.Cache, ref *reference.Reference) (*PullResult, error) {
	var result *PullResult
	var err error
	if ref.IsLocal() {
		result, err = pullLocal(c, ref)
	} else {
		result, err = pullRegistry(ctx, client, c, ref)
	}
	if err != nil {
		return nil, err
	}

	result.Extracted, err = c.Extract(result.Digest)
	if err != nil {
		return nil, err
	}
	slog.DebugContext(ctx, "bundle pulled",
		"reference", result.Reference,
		"digest", result.Digest,
		"directory", result.Extracted,
	)
	return result, nil
}

// Stores the archive of the registry resource ref names in c, downloading it
// through client unless c already holds it.
func pullRegistry(ctx context.Context, client *Client, c *cache.Cache, ref *reference.Reference) (*PullResult, error) {
	if client == nil {
		return nil, crex.Developerf(ErrMissingClient, "%q names a resource in a registry, which is pulled through a client", ref)
	}
	rel, err := ResolveRelease(ctx, client, ref)
	if err != nil {
		return nil, err
	}
	frozen, err := freeze(ref, rel)
	if err != nil {
		return nil, err
	}
	entry, err := fetchArchive(ctx, client, c, frozen, rel.Version)
	if err != nil {
		return nil, err
	}
	return &PullResult{
		Reference: frozen.String(),
		Version:   rel.Version,
		Digest:    entry.Digest,
		Size:      entry.Size,
	}, nil
}

// Returns ref frozen to rel, the release it resolves to: the version of rel
// and its build's digest.
//
// A ref frozen to another build is refused with [cache.ErrInvalidArchive]. A
// release with an invalid digest or version is the registry's fault, and fails
// with [ErrInvalidRelease].
func freeze(ref *reference.Reference, rel *Release) (*reference.Reference, error) {
	digest, err := reference.ParseDigest(rel.Digest)
	if err != nil {
		return nil, crex.From(err).
			Is(ErrInvalidRelease).
			Blame(crex.BlameSystem).
			Err()
	}
	if ref.IsFrozen() && !ref.Digest().Equal(digest) {
		return nil, crex.Newf(cache.ErrInvalidArchive, "%q names the build with digest %q, but the release with version %s in the registry holds the build with digest %q", ref, ref.Digest(), rel.Version, digest)
	}
	version, err := reference.ParseVersion(rel.Version)
	if err != nil {
		return nil, crex.From(err).
			Is(ErrInvalidRelease).
			Blame(crex.BlameSystem).
			Err()
	}
	frozen, err := reference.New(ref.Identifier, version.Constraint(), digest)
	if err != nil {
		return nil, crex.From(err).
			Is(ErrInvalidRelease).
			Blame(crex.BlameSystem).
			Err()
	}
	return frozen, nil
}

// Returns the entry of c that holds the archive frozen names, downloading
// the archive of version through client when c does not hold it.
func fetchArchive(ctx context.Context, client *Client, c *cache.Cache, frozen *reference.Reference, version string) (*cache.Entry, error) {
	digest := frozen.Digest().String()
	entry, err := c.Get(digest)
	if err == nil {
		slog.DebugContext(ctx, "bundle found in the cache", "reference", frozen.String())
		return entry, nil
	}
	if !errors.Is(err, cache.ErrEntryNotFound) {
		return nil, err
	}
	slog.DebugContext(ctx, "bundle not found in the cache", "reference", frozen.String())
	body, err := client.ExportRelease(ctx, frozen.Namespace(), frozen.Name(), version)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	return c.PutWithDigest(frozen.String(), digest, body)
}

// Stores the local bundle ref names in c, unless ref is frozen and c already
// holds its digest.
func pullLocal(c *cache.Cache, ref *reference.Reference) (*PullResult, error) {
	entry, err := putLocal(c, ref)
	if err != nil {
		return nil, err
	}

	digest, err := reference.ParseDigest(entry.Digest)
	if err != nil {
		return nil, crex.Wrap(cache.ErrInvalidEntry, err)
	}
	frozen, err := reference.New(ref.Identifier, nil, digest)
	if err != nil {
		return nil, crex.Wrap(cache.ErrInvalidEntry, err)
	}

	return &PullResult{
		Reference: frozen.String(),
		Digest:    entry.Digest,
		Size:      entry.Size,
	}, nil
}

// Returns the cache entry of the local bundle ref names, putting the file into
// c when needed.
func putLocal(c *cache.Cache, ref *reference.Reference) (*cache.Entry, error) {
	if ref.IsFrozen() {
		entry, err := c.Get(ref.Digest().String())
		if err == nil {
			return entry, nil
		}
		if !errors.Is(err, cache.ErrEntryNotFound) {
			return nil, err
		}
	}

	f, err := os.Open(ref.LocalPath())
	if err != nil {
		return nil, crex.From(crex.Explain(err)).
			Reason("bundle file %s could not be opened", ref.LocalPath()).
			Err()
	}
	defer f.Close()

	if ref.IsFrozen() {
		return c.PutWithDigest(ref.String(), ref.Digest().String(), f)
	}
	return c.Put(ref.String(), f)
}
