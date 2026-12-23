package bundle

import (
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest"
	"github.com/cruciblehq/crux/reference"
)

// A service of a plan, with the ingress it serves and the binding of each of
// its dependencies.
type Service struct {
	ID       string             `codec:"id"`                 // Identifier of the service in the plan.
	Ref      string             `codec:"ref"`                // Reference to the service's bundle, frozen with its digest.
	Args     manifest.Args      `codec:"args,omitempty"`     // Named arguments for the service.
	Ingress  manifest.Ingress   `codec:"ingress,omitempty"`  // Ports the service serves.
	Bindings map[string]Binding `codec:"bindings,omitempty"` // Binding of each dependency, by the dependency's local name.
}

// Validates the service.
//
// The ID must be a service ID, the reference must name a service and be
// frozen, and the args and the ingress must be valid. Fails with
// [ErrInvalidService].
func (s Service) Validate() error {
	if err := manifest.ValidateServiceID(s.ID); err != nil {
		return crex.Wrap(ErrInvalidService, err)
	}
	if err := s.validateRef(); err != nil {
		return crex.AtName(err, "service", s.ID)
	}
	if err := s.Args.Validate(); err != nil {
		return crex.AtName(crex.Wrap(ErrInvalidService, err), "service", s.ID)
	}
	if err := s.Ingress.Validate(); err != nil {
		return crex.AtName(crex.Wrap(ErrInvalidService, err), "service", s.ID)
	}
	return nil
}

// Fails with [ErrInvalidService] when the reference does not name a service,
// or has no digest.
func (s Service) validateRef() error {
	ref, err := reference.Parse(s.Ref, string(manifest.TypeService))
	if err != nil {
		return crex.Wrap(ErrInvalidService, err)
	}
	if !ref.IsFrozen() {
		return crex.Newf(ErrInvalidService, "reference %q has no digest", s.Ref)
	}
	return nil
}

// Validates each service, and that no two have the same ID.
func ValidateAllServices(services []Service) error {
	seen := make(map[string]bool, len(services))
	for i, s := range services {
		if err := s.Validate(); err != nil {
			return crex.At(err, "service", i+1)
		}
		if seen[s.ID] {
			return crex.Newf(ErrInvalidService, "service ID %q appears more than once", s.ID)
		}
		seen[s.ID] = true
	}
	return nil
}
