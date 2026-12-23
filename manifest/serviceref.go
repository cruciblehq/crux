package manifest

import (
	"maps"
	"slices"

	"github.com/cruciblehq/crux/crex"
)

// A reference to a service and its dependency bindings.
type ServiceRef struct {
	Ref                         // Reference to the service resource.
	Bindings map[string]Binding `codec:"bindings,omitempty"` // Binding of each dependency, by the dependency's local name.
}

// Validates the service.
//
// The ref must name a service and have an ID. Each dependency name must be an
// ID, and each binding must name a service ID.
func (s ServiceRef) Validate() error {
	if err := s.Ref.validateService(); err != nil {
		return err
	}
	for _, name := range slices.Sorted(maps.Keys(s.Bindings)) {
		if !IsID(name) {
			return crex.Newf(ErrInvalidRef, "dependency name %q is not %s", name, IDRule)
		}
		if err := ValidateServiceID(s.Bindings[name].Service); err != nil {
			return crex.AtName(crex.Wrap(ErrInvalidRef, err), "binding", name)
		}
	}
	return nil
}
