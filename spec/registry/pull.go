package registry

import (
	"context"
	"errors"
	"os"

	"github.com/cruciblehq/spec/reference"
	"github.com/cruciblehq/spec/registry/cache"
	"github.com/cruciblehq/utils-go/crex"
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
// For a resource in a registry, client must not be nil. The version is
// resolved through the registry, applying the version constraint in ref.
// The archive with that version's digest is used from c when present, and
// is downloaded and stored otherwise. For a local package archive, client
// is not used and may be nil. When ref is frozen and c holds its digest,
// the cached archive is used. Otherwise the file is copied into c. A frozen
// ref whose file has another digest is refused with an error wrapping
// [cache.ErrDigestMismatch].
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
		return nil, crex.Wrap(ErrCacheOperation, err)
	}
	return result, nil
}

// Stores the archive of the registry resource ref names in c, downloading it
// through client unless c already holds it.
func pullRegistry(ctx context.Context, client *Client, c *cache.Cache, ref *reference.Reference) (*PullResult, error) {
	if client == nil {
		return nil, crex.ProgrammingError("cannot pull resource", "a registry client is required").
			Cause(crex.Newf(ErrMissingClient, "%q names a resource in a registry, which is pulled through a client", ref)).
			Err()
	}

	ver, err := ResolveVersion(ctx, client, ref)
	if err != nil {
		return nil, crex.Wrap(ErrResolveVersion, err)
	}
	if ver.Digest == nil || *ver.Digest == "" {
		return nil, ErrNoArchive
	}
	digest, err := reference.ParseDigest(*ver.Digest)
	if err != nil {
		return nil, crex.Wrap(ErrDigestInvalid, err)
	}
	frozen, err := reference.New(&ref.Identifier, ver.String, digest)
	if err != nil {
		return nil, err
	}

	entry, err := c.Get(digest.String())
	if errors.Is(err, cache.ErrNotFound) {
		body, err := client.DownloadArchive(ctx, ref.Namespace(), ref.Name(), ver.String)
		if err != nil {
			return nil, crex.Wrap(ErrDownload, err)
		}
		defer body.Close()
		entry, err = c.PutWithDigest(frozen.String(), digest.String(), body)
		if err != nil {
			return nil, crex.Wrap(ErrCacheOperation, err)
		}
	} else if err != nil {
		return nil, crex.Wrap(ErrCacheOperation, err)
	}

	return &PullResult{
		Reference: frozen.String(),
		Version:   ver.String,
		Digest:    entry.Digest,
		Size:      entry.Size,
	}, nil
}

// Stores the local package archive ref names in c, unless ref is frozen and c
// already holds its digest.
func pullLocal(c *cache.Cache, ref *reference.Reference) (*PullResult, error) {
	entry, err := storeLocal(c, ref)
	if err != nil {
		return nil, err
	}

	digest, err := reference.ParseDigest(entry.Digest)
	if err != nil {
		return nil, crex.Wrap(ErrCacheOperation, err)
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

// Returns the cache entry of the local package archive ref names, copying
// the file into c when needed.
func storeLocal(c *cache.Cache, ref *reference.Reference) (*cache.Entry, error) {
	if ref.IsFrozen() {
		entry, err := c.Get(ref.Digest().String())
		if err == nil {
			return entry, nil
		}
		if !errors.Is(err, cache.ErrNotFound) {
			return nil, crex.Wrap(ErrCacheOperation, err)
		}
	}

	f, err := os.Open(ref.LocalPath())
	if err != nil {
		return nil, crex.Wrapf(ErrFileSystemOperation, err, "local file %q", ref.LocalPath())
	}
	defer f.Close()

	var entry *cache.Entry
	if ref.IsFrozen() {
		entry, err = c.PutWithDigest(ref.String(), ref.Digest().String(), f)
	} else {
		entry, err = c.Put(ref.String(), f)
	}
	if err != nil {
		return nil, crex.Wrap(ErrCacheOperation, err)
	}
	return entry, nil
}
