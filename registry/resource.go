package registry

import (
	"github.com/cruciblehq/crux/spec/reference"
	"github.com/cruciblehq/crux/utils/crex"
)

// Properties a client sets when creating a resource.
//
// The name is not among them. It comes from the path the resource is created
// at. Neither the name nor the type can change once created. The media type is
// [MediaTypeResourceInfo].
type ResourceInfo struct {
	Type        string `codec:"type"`        // Resource type (e.g., "widget", "service").
	Description string `codec:"description"` // Description.
}

// Validates the resource info.
//
// The type must contain only lowercase letters ([reference.ValidateType]).
func (info *ResourceInfo) Validate() error {
	if err := reference.ValidateType(info.Type); err != nil {
		return crex.Wrap(ErrInvalidResource, err)
	}
	return nil
}

// Fields a client can change on an existing resource.
//
// The media type is [MediaTypeResourceUpdate].
type ResourceUpdate struct {
	Description string `codec:"description"` // Description.
}

// Validates the resource update.
//
// Any description is valid, so this always returns nil. It exists so that
// every wire type has a Validate method.
func (u *ResourceUpdate) Validate() error {
	return nil
}

// Groups the releases of one artifact.
//
// Its releases are not included. List them with [Registry.ListReleases]. The
// media type is [MediaTypeResource].
type Resource struct {
	Namespace     string  `codec:"namespace"`      // Namespace this resource belongs to.
	Name          string  `codec:"name"`           // Resource name.
	Type          string  `codec:"type"`           // Resource type (e.g., "widget", "service").
	Description   string  `codec:"description"`    // Description.
	LatestVersion *string `codec:"latest_version"` // Version of the highest public release, by semantic version order; null when the resource has no public release.
	ReleaseCount  int     `codec:"release_count"`  // Number of releases for this resource.
	CreatedAt     int64   `codec:"created_at"`     // When the resource was created.
	UpdatedAt     int64   `codec:"updated_at"`     // When the resource was last updated.
}

// Validates the resource.
func (r *Resource) Validate() error {
	if err := reference.ValidateNamespace(r.Namespace); err != nil {
		return crex.Wrap(ErrInvalidResource, err)
	}
	if err := reference.ValidateName(r.Name); err != nil {
		return crex.Wrap(ErrInvalidResource, err)
	}
	if err := reference.ValidateType(r.Type); err != nil {
		return crex.Wrap(ErrInvalidResource, err)
	}
	if r.LatestVersion != nil {
		if err := validateVersionString(*r.LatestVersion); err != nil {
			return crex.Wrap(ErrInvalidResource, err)
		}
	}
	if err := validateCount(r.ReleaseCount); err != nil {
		return crex.Wrap(ErrInvalidResource, err)
	}
	if err := validateTimestamps(r.CreatedAt, r.UpdatedAt); err != nil {
		return crex.Wrap(ErrInvalidResource, err)
	}
	return nil
}

// One page of resources.
//
// The media type is [MediaTypeResourceList].
type ResourceList struct {
	Resources  []Resource `codec:"resources"`             // Resources in the page.
	NextCursor string     `codec:"next_cursor,omitempty"` // Cursor of the next page; empty on the last page.
}

// Validates the resource list.
func (l *ResourceList) Validate() error {
	for i := range l.Resources {
		if err := l.Resources[i].Validate(); err != nil {
			return crex.Wrap(ErrInvalidResource, err)
		}
	}
	return nil
}
