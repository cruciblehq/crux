package registry

import (
	"context"
	"errors"
	"log/slog"

	"github.com/cruciblehq/spec/reference"
	"github.com/cruciblehq/utils-go/crex"
)

const (
	descResolveRelease     = "cannot resolve release"
	recoveryResolveRelease = "Check the reference and its version, or push the missing release, then try again."
)

// Resolves a reference to a specific release with full metadata.
//
// First checks that the resource exists and has the type of the reference, and
// returns a user error wrapping [ErrReleaseNotFound] or [ErrInvalidResourceType]
// if not. Then lists every release and finds the one with the highest version
// that satisfies the version constraint, and returns a user error wrapping
// [ErrReleaseNotFound] if none does. Returns the full [Release] with digest
// and archive details.
func ResolveRelease(ctx context.Context, client *Client, ref *reference.Reference) (*Release, error) {
	if err := checkResourceType(ctx, client, ref); err != nil {
		return nil, err
	}

	return resolveVersionConstraint(ctx, client, ref)
}

// Checks that the resource ref names exists and has the type of ref in the
// registry.
func checkResourceType(ctx context.Context, client *Client, ref *reference.Reference) error {
	res, err := client.ReadResource(ctx, ref.Namespace(), ref.Name())
	var regErr *Error
	if errors.As(err, &regErr) && regErr.Code == ErrorCodeNotFound {
		return crex.UserErrorf(descResolveRelease, "resource %q does not exist on the registry", ref.Path()).
			Recovery(recoveryResolveRelease).
			Cause(crex.Wrap(ErrReleaseNotFound, err)).
			Err()
	}
	if err != nil {
		return err
	}

	if res.Type != ref.Type() {
		return crex.UserErrorf(descResolveRelease, "resource %q has type %q where %q is expected", ref.Path(), res.Type, ref.Type()).
			Recovery("Check that the reference names a resource of the expected type.").
			Cause(ErrInvalidResourceType).
			Err()
	}
	return nil
}

// Resolves a version constraint to the release with the highest matching
// version.
//
// Reads every page of the resource's releases.
func resolveVersionConstraint(ctx context.Context, client *Client, ref *reference.Reference) (*Release, error) {
	var releases []Release
	page := Page{}
	for {
		list, err := client.ListReleases(ctx, ref.Namespace(), ref.Name(), page)
		if err != nil {
			return nil, err
		}
		releases = append(releases, list.Releases...)
		if list.NextCursor == "" {
			break
		}
		page.Cursor = list.NextCursor
	}

	if len(releases) == 0 {
		return nil, crex.UserErrorf(descResolveRelease, "resource %q has no releases", ref.Path()).
			Recovery(recoveryResolveRelease).
			Cause(ErrReleaseNotFound).
			Err()
	}

	latestVersion := FindLatestVersion(releases, ref.Version())
	if latestVersion == nil {
		return nil, crex.UserErrorf(descResolveRelease, "resource %q has no release that satisfies the constraint %q", ref.Path(), ref.Version()).
			Recovery(recoveryResolveRelease).
			Cause(ErrReleaseNotFound).
			Err()
	}

	return client.ReadRelease(ctx, ref.Namespace(), ref.Name(), latestVersion.String())
}

// Finds the highest version among releases that satisfies the given constraint.
//
// Iterates through all releases, filtering their versions by the constraint
// and comparing them to find the highest match. Returns the parsed version of
// the latest match or nil if no release has a version that satisfies the
// constraint.
func FindLatestVersion(releases []Release, constraint *reference.VersionConstraint) *reference.Version {
	var latestVersion *reference.Version

	for _, r := range releases {
		parsedVersion := tryParseMatchingVersion(r, constraint)
		if parsedVersion == nil {
			continue
		}

		if latestVersion == nil {
			latestVersion = parsedVersion
		} else {
			cmp, valid := parsedVersion.Compare(latestVersion)
			if valid && cmp > 0 {
				latestVersion = parsedVersion
			}
		}
	}

	return latestVersion
}

// Attempts to parse the version of a release and match it against the given
// constraint.
//
// Returns the parsed version if it matches the constraint, or nil if parsing
// failed, the version doesn't match, or any other error occurred.
func tryParseMatchingVersion(r Release, constraint *reference.VersionConstraint) *reference.Version {
	parsedVersion, err := reference.ParseVersion(r.Version)
	if err != nil {
		slog.Warn("skipping release with malformed version from registry", "version", r.Version, "error", err.Error())
		return nil
	}

	matches, err := constraint.MatchesVersion(parsedVersion)
	if err != nil {
		slog.Warn("error checking version constraint", "version", r.Version, "error", err.Error())
		return nil
	}

	if !matches {
		return nil
	}

	return parsedVersion
}
