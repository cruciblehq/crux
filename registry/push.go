package registry

import (
	"context"
	"errors"
	"io"
	"log/slog"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/reference"
	"github.com/cruciblehq/crux/registry/cache"
)

// Pushes a resource bundle to the source's registry.
//
// Resolves the resource identifier, checks that the namespace exists, creates
// the resource if needed, then creates the release from the archive and adds
// the archive to the source's local cache. The version may be written in any
// form [reference.ParseVersion] accepts. Push sends only its canonical form,
// as [reference.Version.String] writes it, so build metadata and a "v"
// prefix are dropped. A release holds one build, so the resource must not
// have a release with this version yet. Returns [ErrReleaseExists] if it
// does, or [ErrReleaseSuperseded] if a public release with the same major and
// minor has a higher version.
func (s Source) Push(ctx context.Context, name, resourceType, version string, archive io.ReadSeeker) error {
	pushed, err := s.ReleaseReference(name, resourceType, version)
	if err != nil {
		return err
	}
	v, _ := pushed.Version().ExactVersion()
	canonical := v.String()

	client, err := NewClient(s.registry, s.credentials, nil)
	if err != nil {
		return err
	}

	if err := verifyNamespace(ctx, client, pushed.Namespace()); err != nil {
		return err
	}

	if err := ensureResource(ctx, client, pushed.Namespace(), pushed.Name(), resourceType); err != nil {
		return err
	}

	return createRelease(ctx, client, s.cache, pushed, canonical, archive)
}

// Returns the reference to one release of a resource in the source's registry,
// from the resource's name and type and the release's version, as a manifest
// gives them.
//
// The version may be written in any form [reference.ParseVersion] accepts.
// Fails with [ErrInvalidIdentifier] when the name or type is not valid, and
// [ErrInvalidVersion] when the version is not.
func (s Source) ReleaseReference(name, resourceType, version string) (*reference.Reference, error) {
	id, err := reference.ParseIdentifier(name, resourceType)
	if err != nil {
		return nil, crex.Wrap(ErrInvalidIdentifier, err)
	}
	v, err := reference.ParseVersion(version)
	if err != nil {
		return nil, crex.Wrap(ErrInvalidVersion, err)
	}
	released, err := reference.NewIdentifier(id.Type(), s.registry, id.Namespace(), id.Name())
	if err != nil {
		return nil, crex.Wrap(ErrInvalidIdentifier, err)
	}
	ref, err := reference.New(released, v.Constraint(), nil)
	if err != nil {
		return nil, crex.Wrap(ErrInvalidIdentifier, err)
	}
	return ref, nil
}

// Checks that the namespace exists in the registry.
//
// Returns [ErrNamespaceNotFound] on a 404 response, or the client's error for
// other failures.
func verifyNamespace(ctx context.Context, client *Client, namespace string) error {
	_, err := client.ReadNamespace(ctx, namespace)
	if err == nil {
		return nil
	}

	var regErr *Error
	if errors.As(err, &regErr) && regErr.Code == ErrorCodeNotFound {
		return crex.Wrap(ErrNamespaceNotFound, err)
	}

	return err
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
		return err
	}

	_, err = client.CreateResource(ctx, namespace, resource, ResourceInfo{Type: resourceType})
	return err
}

// Creates the release of the resource that ref names from archive.
//
// Returns [ErrReleaseExists] if the resource has a release with this version,
// and [ErrReleaseSuperseded] if a public release with the same major and minor
// has a higher version. After the release is created, rewinds archive and adds
// it to the local cache in cacheDir, under ref.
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
		return err
	}

	if err := updateLocalCache(cacheDir, ref.String(), archive, created.Digest); err != nil {
		// The release was created, so the cache only saves a later download.
		slog.DebugContext(ctx, "failed to add the pushed bundle to the local cache",
			"reference", ref.String(),
			"error", err,
		)
	}

	return nil
}

// Adds the pushed bundle to the local cache in cacheDir.
//
// Reads archive from its start and stores it for the reference ref, checking
// that it has the digest the registry reported. This keeps the local cache in
// sync with the registry, so a later pull does not download it again.
func updateLocalCache(cacheDir, ref string, archive io.ReadSeeker, digest string) error {
	if _, err := archive.Seek(0, io.SeekStart); err != nil {
		return crex.From(crex.Explain(err)).
			Reason("the archive could not be read again from its start").
			Err()
	}

	localCache, err := cache.Open(cacheDir)
	if err != nil {
		return err
	}
	defer localCache.Close()

	_, err = localCache.PutWithDigest(ref, digest, archive)
	return err
}
