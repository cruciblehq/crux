package registry

import (
	"github.com/cruciblehq/crux/spec/reference"
	"github.com/cruciblehq/crux/utils/crex"
)

// Properties a client sets when creating a namespace.
//
// The name is not among them. It comes from the path the namespace is created
// at, and cannot change. Fields the server manages appear only in response
// types. The media type is [MediaTypeNamespaceInfo].
type NamespaceInfo struct {
	Description string `codec:"description"` // Description.
}

// Validates the namespace info.
//
// Any description is valid, so this always returns nil. It exists so that
// every wire type has a Validate method.
func (info *NamespaceInfo) Validate() error {
	return nil
}

// Fields a client can change on an existing namespace.
//
// The media type is [MediaTypeNamespaceUpdate].
type NamespaceUpdate struct {
	Description string `codec:"description"` // Description.
}

// Validates the namespace update.
//
// Any description is valid, so this always returns nil. It exists so that
// every wire type has a Validate method.
func (u *NamespaceUpdate) Validate() error {
	return nil
}

// Namespace, which groups resources under one name.
//
// Its resources are not included. List them with [Registry.ListResources].
// The media type is [MediaTypeNamespace].
type Namespace struct {
	Name          string `codec:"name"`           // Namespace name.
	Description   string `codec:"description"`    // Description.
	ResourceCount int    `codec:"resource_count"` // Number of resources in this namespace.
	CreatedAt     int64  `codec:"created_at"`     // When the namespace was created.
	UpdatedAt     int64  `codec:"updated_at"`     // When the namespace was last updated.
}

// Validates the namespace.
func (ns *Namespace) Validate() error {
	if err := reference.ValidateNamespace(ns.Name); err != nil {
		return crex.Wrap(ErrInvalidNamespace, err)
	}
	if err := validateCount(ns.ResourceCount); err != nil {
		return crex.Wrap(ErrInvalidNamespace, err)
	}
	if err := validateTimestamps(ns.CreatedAt, ns.UpdatedAt); err != nil {
		return crex.Wrap(ErrInvalidNamespace, err)
	}
	return nil
}

// One page of namespaces.
//
// Namespaces may be empty if the registry contains no namespaces. The media
// type is [MediaTypeNamespaceList].
type NamespaceList struct {
	Namespaces []Namespace `codec:"namespaces"`            // Namespaces in the page.
	NextCursor string      `codec:"next_cursor,omitempty"` // Cursor of the next page; empty on the last page.
}

// Validates the namespace list.
func (l *NamespaceList) Validate() error {
	for i := range l.Namespaces {
		if err := l.Namespaces[i].Validate(); err != nil {
			return crex.Wrap(ErrInvalidNamespace, err)
		}
	}
	return nil
}
