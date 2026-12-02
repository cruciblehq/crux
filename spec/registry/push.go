package registry

import (
	"context"
	"errors"
	"io"
	"log/slog"

	"github.com/cruciblehq/spec/reference"
	"github.com/cruciblehq/spec/registry/cache"
	"github.com/cruciblehq/utils-go/crex"
)

// Pushes a resource package to the source's registry.
//
// Resolves the resource identifier, checks that the namespace exists, creates
// the resource if needed, then creates the release from the archive and adds
// the archive to the source's local cache. The version may be written in any
// form [reference.ParseVersion] accepts. Push sends only its canonical form,
// as [reference.Version.String] writes it, so build metadata and a "v" prefix
// are dropped. A release holds one build, so the resource must not have a
// release with this version yet. Returns [ErrReleaseExists] if it does, or
// [ErrReleaseSuperseded] if a public release with the same major and minor has
// a higher version.
func (s Source) Push(ctx context.Context, name, resourceType, version string, archive io.ReadSeeker) error {
	id, err := reference.ParseIdentifier(name, resourceType)
	if err != nil {
		return crex.Wrap(ErrInvalidIdentifier, err)
	}

	v, err := reference.ParseVersion(version)
	if err != nil {
		return crex.Wrap(ErrInvalidVersion, err)
	}
	canonical := v.String()

	pushedID, err := reference.NewIdentifier(id.Type(), s.registry, id.Namespace(), id.Name())
	if err != nil {
		return crex.Wrap(ErrInvalidIdentifier, err)
	}
	pushed, err := reference.New(pushedID, canonical, nil)
	if err != nil {
		return crex.Wrap(ErrInvalidVersion, err)
	}

	client, err := NewClient(s.registry, s.credentials, nil)
	if err != nil {
		return err
	}

	if err := verifyNamespace(ctx, client, id.Namespace()); err != nil {
		return err
	}

	if err := ensureResource(ctx, client, id.Namespace(), id.Name(), resourceType); err != nil {
		return err
	}

	return createRelease(ctx, client, s.cache, pushed, canonical, archive)
}

// Checks that the namespace exists in the registry.
//
// Returns [ErrNamespaceNotFound] on a 404 response, or [ErrRegistryOperation]
// for other failures.
func verifyNamespace(ctx context.Context, client *Client, namespace string) error {
	_, err := client.ReadNamespace(ctx, namespace)
	if err == nil {
		return nil
	}

	var regErr *Error
	if errors.As(err, &regErr) && regErr.Code == ErrorCodeNotFound {
		return crex.Wrap(ErrNamespaceNotFound, err)
	}

	return crex.Wrap(ErrRegistryOperation, err)
}

// Ensures the resource exists, creating it if necessary.
//
// Looks up the resource and creates it with the given type if it does not
// yet exist.
func ensureResource(ctx context.Context, client *Client, namespace, resource, resourceType string) error {
	_, err := client.ReadResource(ctx, namespace, resource)
	if err == nil {
		return nil
	}

	var regErr *Error
	if !errors.As(err, &regErr) || regErr.Code != ErrorCodeNotFound {
		return crex.Wrap(ErrRegistryOperation, err)
	}

	_, err = client.CreateResource(ctx, namespace, resource, ResourceInfo{Type: resourceType})
	if err != nil {
		return crex.Wrap(ErrRegistryOperation, err)
	}

	return nil
}

// Creates the release of the resource that ref names from archive.
//
// Returns [ErrReleaseExists] if the resource has a release with this version,
// and [ErrReleaseSuperseded] if a public release with the same major and minor
// has a higher version. After the release is created, rewinds archive and adds
// it to the local cache in cacheDir, recorded for ref.
func createRelease(ctx context.Context, client *Client, cacheDir string, ref *reference.Reference, version string, archive io.ReadSeeker) error {
	created, err := client.CreateRelease(ctx, ref.Namespace(), ref.Name(), version, ReleaseInfo{}, archive)
	var regErr *Error
	switch {
	case err == nil:
	case errors.As(err, &regErr) && regErr.Code == ErrorCodeReleaseExists:
		return crex.Wrap(ErrReleaseExists, err)
	case errors.As(err, &regErr) && regErr.Code == ErrorCodeReleaseSuperseded:
		return crex.Wrap(ErrReleaseSuperseded, err)
	default:
		return crex.Wrap(ErrRegistryOperation, err)
	}

	if err := updateLocalCache(cacheDir, ref.String(), archive, created.Digest); err != nil {
		// Cache errors are just logged, since the release was created.
		slog.Error("failed to update local cache", "error", err)
	}

	return nil
}

// Adds the pushed package to the local cache in cacheDir.
//
// Reads archive from its start and stores it for the reference ref, checking
// that it has the digest the registry reported. This keeps the local cache in
// sync with the registry, so a later pull does not download it again.
func updateLocalCache(cacheDir, ref string, archive io.ReadSeeker, digest string) error {
	if _, err := archive.Seek(0, io.SeekStart); err != nil {
		return crex.Wrap(ErrFileSystemOperation, err)
	}

	localCache, err := cache.Open(cacheDir)
	if err != nil {
		return crex.Wrap(ErrCacheOperation, err)
	}
	defer localCache.Close()

	if _, err := localCache.PutWithDigest(ref, digest, archive); err != nil {
		return crex.Wrap(ErrCacheOperation, err)
	}
	return nil
}
