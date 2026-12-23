package manifest

import (
	"maps"
	"slices"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/reference"
)

// A dependency on a resource, and a description of what the dependency is for.
//
// The resource is an interface or a service. The reference names no type,
// since the type is read from the registry when the plan is built.
type Requirement struct {
	Ref         string `codec:"ref"`         // Reference to the resource, with a version or a range.
	Description string `codec:"description"` // What the service uses the dependency for.
}

// Validates the requirement.
//
// The reference must have a version, and the description must be set. The
// reference is parsed with the interface type as its context type only to
// check its syntax. The context type does not decide the resource's type.
func (r Requirement) Validate() error {
	ref, err := reference.Parse(r.Ref, string(TypeInterface))
	if err != nil {
		return crex.Wrap(ErrInvalidRequirement, err)
	}
	if ref.Version() == nil {
		return crex.Newf(ErrInvalidRequirement, "reference %q has no version", r.Ref)
	}
	if r.Description == "" {
		return crex.Newf(ErrInvalidRequirement, "the requirement has no description")
	}
	return nil
}

// Validates a service's requirements, keyed by the dependency's local name.
//
// Each name must be an ID, since it becomes part of a DNS name, and each
// requirement must be valid.
func validateAllRequirements(requires map[string]Requirement) error {
	for _, name := range slices.Sorted(maps.Keys(requires)) {
		if !IsID(name) {
			return crex.Newf(ErrInvalidService, "dependency name %q is not %s", name, IDRule)
		}
		if err := requires[name].Validate(); err != nil {
			return crex.AtName(crex.Wrap(ErrInvalidService, err), "dependency", name)
		}
	}
	return nil
}
