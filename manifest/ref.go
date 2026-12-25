package manifest

import (
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/reference"
)

// Identifies a resource with a reference, an optional identifier, and arguments.
//
// [Ref.Ref] names the resource. [Ref.ID] names one use of the resource, so
// several uses of the same resource can be told apart. [Ref.Args] parameterize
// the resource.
type Ref struct {

	// Identifier for this use of the resource.
	//
	// Empty when the reference needs no name of its own.
	ID string `codec:"id,omitempty"`

	// Where the resource comes from.
	//
	// Either "namespace/name version", resolved by a registry, or a file URL
	// such as "file:dist/api.tar.zst" naming a local bundle. A relative path
	// is resolved against the directory of the manifest it is read from.
	Ref string `codec:"ref"`

	// Named arguments for the referenced resource.
	//
	// Maps parameter names to their string values. Each key must match a
	// parameter declared in the resource's schema.
	Args Args `codec:"args,omitempty"`
}

// Validates the ref.
//
// The ID, when set, must be a service ID. The reference must be set, and the
// arguments valid.
func (r *Ref) Validate() error {
	if r.ID != "" {
		if err := ValidateServiceID(r.ID); err != nil {
			return crex.Wrap(ErrInvalidRef, err)
		}
	}
	if r.Ref == "" {
		return crex.Newf(ErrInvalidRef, "the reference names no resource")
	}
	if err := r.Args.Validate(); err != nil {
		return crex.Wrap(ErrInvalidRef, err)
	}
	return nil
}

// Validates the ref as one that names a service.
//
// The ref must be valid, have an ID, and its reference must name a service
// ([reference.Parse]). Fails with [ErrInvalidService].
func (r *Ref) validateService() error {
	if err := r.Validate(); err != nil {
		return crex.Wrap(ErrInvalidService, err)
	}
	if r.ID == "" {
		return crex.Newf(ErrInvalidService, "the service with reference %q has no ID", r.Ref)
	}
	if _, err := reference.Parse(r.Ref, string(TypeService)); err != nil {
		return crex.AtName(crex.Wrap(ErrInvalidService, err), "service", r.ID)
	}
	return nil
}

// Fails with [ErrInvalidService] when a service ID appears more than once in
// ids.
func validateServiceIDUniqueness(ids []string) error {
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		if seen[id] {
			return crex.Newf(ErrInvalidService, "service ID %q appears more than once", id)
		}
		seen[id] = true
	}
	return nil
}
