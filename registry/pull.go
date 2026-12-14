package registry

import (
	"context"
	"errors"
	"os"

	"github.com/cruciblehq/crux/spec/reference"
	"github.com/cruciblehq/crux/spec/registry/cache"
	"github.com/cruciblehq/crux/utils/crex"
)

// Holds the output of a successful [Pull] call.
//
// Digest and Size always reflect the archive content, whether it was newly
// stored or already in the cache. Extracted remains valid until the cache
// entry is removed.
type PullResult struct {
	Reference string // Reference frozen to the pulled archive: version and digest for a registry, digest for a local file.
	Version   string // Version pulled; empty for a local file.
	Digest    string // Digest of the archive.
	Size      int64  // Size of the archive in bytes.
	Extracted string // Local directory holding the extracted archive.
}

// Pulls the archive ref names into c and extracts it.
//
// For a resource in a registry, client must not be nil. The release is resolved
// through the registry, applying the version constraint in ref. When ref is
// frozen, the release must hold the build with ref's digest. The archive with
// that release's digest is used from c when present, and is downloaded and
// stored otherwise. For a local package archive, client is not used and may be
// nil. When ref is frozen and c holds its digest, the cached archive is used.
// Otherwise the file is copied into c. A frozen ref whose release or file has
// another digest is refused with an error wrapping [cache.ErrInvalidArchive].
// Returns an error wrapping [ErrMissingClient], a defect of the caller, when
// ref names a resource in a registry and client is nil, and [ErrInvalidRelease],
// the fault of the registry, when the release it resolves has an invalid
// digest or version.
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
// and the digest of its build.
//
// A ref frozen to another build is refused with an error wrapping
// [cache.ErrInvalidArchive]. A release with an invalid digest or
// version is the fault of the registry, and fails with an error
// wrapping [ErrInvalidRelease].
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
	frozen, err := reference.New(&ref.Identifier, rel.Version, digest)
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
		return entry, nil
	}
	if !errors.Is(err, cache.ErrEntryNotFound) {
		return nil, err
	}
	body, err := client.DownloadArchive(ctx, frozen.Namespace(), frozen.Name(), version)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	return c.PutWithDigest(frozen.String(), digest, body)
}

// Stores the local package archive ref names in c, unless ref is frozen and c
// already holds its digest.
func pullLocal(c *cache.Cache, ref *reference.Reference) (*PullResult, error) {
	entry, err := putLocal(c, ref)
	if err != nil {
		return nil, err
	}

	digest, err := reference.ParseDigest(entry.Digest)
	if err != nil {
		return nil, crex.Wrap(cache.ErrInvalidEntry, err)
	}
	frozen, err := reference.New(&ref.Identifier, "", digest)
	if err != nil {
		return nil, err
	}

	return &PullResult{
		Reference: frozen.String(),
		Digest:    entry.Digest,
		Size:      entry.Size,
	}, nil
}

// Returns the cache entry of the local package archive ref names, putting
// the file into c when needed.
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
		return nil, err
	}
	defer f.Close()

	if ref.IsFrozen() {
		return c.PutWithDigest(ref.String(), ref.Digest().String(), f)
	}
	return c.Put(ref.String(), f)
}
