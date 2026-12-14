package manifest

import (
	"github.com/cruciblehq/crux/spec/reference"
	"github.com/cruciblehq/crux/utils/crex"
)

// Identifies a resource with a persistent and parameterized reference string.
//
// [Ref.Ref] names the resource, either in a registry or as a local package
// archive that holds it ([reference.Parse]). [Ref.ID] assigns an identifier
// to the reference when it is used to name a specific instance of a resource
// (e.g. a service in a blueprint). The ID persists from composition through
// plan into state, allowing the resource to be tracked and referenced across
// the deployment lifecycle. The reference may carry [Ref.Args] to parameterize
// the referenced resource.
type Ref struct {

	// Identifier for the resource.
	//
	// Set when the reference names a specific resource (e.g. a service in a
	// blueprint). The ID persists from composition through plan into state.
	ID string `codec:"id,omitempty"`

	// Crucible reference string identifying the resource.
	//
	// Either "namespace/name version", resolved by the registry, or a file URL
	// such as "file:dist/api.tar.zst" naming a local package archive. A
	// relative path is resolved against the directory of the manifest that
	// holds the ref.
	Ref string `codec:"ref"`

	// Named arguments for the referenced resource.
	//
	// Maps parameter names to their string values. Each key must match a
	// parameter declared in the resource's schema.
	Args Args `codec:"args,omitempty"`
}

// Validates the ref.
func (r *Ref) Validate() error {
	if r.ID != "" {
		if err := validateServiceID(r.ID); err != nil {
			return crex.Wrap(ErrInvalidRef, err)
		}
	}
	if r.Ref == "" {
		return crex.Newf(ErrInvalidRef, "the ref names no resource")
	}
	if err := r.Args.Validate(); err != nil {
		return crex.Wrap(ErrInvalidRef, err)
	}
	return nil
}

// Validates a list of services.
//
// Each service must be a valid ref with an ID, and name a service
// ([reference.Parse]). IDs must be unique.
func ValidateServices(services []Ref) error {
	ids := make(map[string]bool, len(services))
	for i := range services {
		s := &services[i]
		if err := s.Validate(); err != nil {
			return crex.At(crex.Wrap(ErrInvalidService, err), "service", i+1)
		}
		if s.ID == "" {
			return crex.Newf(ErrInvalidService, "the service with ref %q has no ID", s.Ref)
		}
		if ids[s.ID] {
			return crex.Newf(ErrInvalidService, "service ID %q appears more than once", s.ID)
		}
		ids[s.ID] = true
		if _, err := reference.Parse(s.Ref, string(TypeService)); err != nil {
			return crex.AtName(crex.Wrap(ErrInvalidService, err), "service", s.ID)
		}
	}
	return nil
}
