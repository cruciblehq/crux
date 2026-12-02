package registry

import (
	"github.com/cruciblehq/spec/reference"
	"github.com/cruciblehq/utils-go/crex"
)

// Properties a client sets when creating a release.
//
// The version is in the URL, and the archive is attached to the request as a
// second part. It has no fields yet; fields set at creation, such as release
// notes, go here. The media type is [MediaTypeReleaseInfo].
type ReleaseInfo struct {
}

// Validates the release info. It has nothing to check yet.
func (info *ReleaseInfo) Validate() error {
	return nil
}

// Registry's record of a resource at one version.
//
// A release is created by uploading its archive, so the size and digest fields
// are always set. The archive is the package of one build, uploaded once and
// never changed, so a release and its digest name exactly one build. A public
// release is final in every other way too. Clients download the archive at
// [ArchivePath]. Includes scoping information to identify the release's
// location. The media type is [MediaTypeRelease].
type Release struct {
	Namespace string `codec:"namespace"`  // Namespace this release belongs to.
	Resource  string `codec:"resource"`   // Resource this release belongs to.
	Version   string `codec:"version"`    // Version of the release (e.g., "1.0.0").
	Public    bool   `codec:"public"`     // Whether the release is public.
	Size      int64  `codec:"size"`       // Archive size in bytes.
	Digest    string `codec:"digest"`     // Archive digest (e.g., "sha256:abc...").
	CreatedAt int64  `codec:"created_at"` // When the release was created.
	UpdatedAt int64  `codec:"updated_at"` // When the release was last updated.
}

// Validates the release.
func (r *Release) Validate() error {
	if err := reference.ValidateNamespace(r.Namespace); err != nil {
		return crex.Wrap(ErrInvalidRelease, err)
	}
	if err := reference.ValidateName(r.Resource); err != nil {
		return crex.Wrap(ErrInvalidRelease, err)
	}
	if err := validateVersionString(r.Version); err != nil {
		return crex.Wrap(ErrInvalidRelease, err)
	}
	if r.Size <= 0 {
		return crex.Wrap(ErrInvalidRelease, crex.Newf(ErrInvalidSize, "archive size %d is not positive", r.Size))
	}
	if err := validateDigest(r.Digest); err != nil {
		return crex.Wrap(ErrInvalidRelease, err)
	}
	if err := validateTimestamps(r.CreatedAt, r.UpdatedAt); err != nil {
		return crex.Wrap(ErrInvalidRelease, err)
	}
	return nil
}

// One page of the releases of a resource.
//
// The media type is [MediaTypeReleaseList].
type ReleaseList struct {
	Releases   []Release `codec:"releases"`              // Releases in the page.
	NextCursor string    `codec:"next_cursor,omitempty"` // Cursor of the next page; empty on the last page.
}

// Validates the release list.
func (l *ReleaseList) Validate() error {
	for i := range l.Releases {
		if err := l.Releases[i].Validate(); err != nil {
			return crex.Wrap(ErrInvalidRelease, err)
		}
	}
	return nil
}
