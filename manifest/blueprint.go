package manifest

import (
	"maps"
	"slices"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/reference"
)

// A blueprint model.
//
// A blueprint declares which resources should be deployed and how they are
// composed and exposed. Building a blueprint resolves those resources and
// their configurations, producing a deployment plan as output.
type Blueprint struct {

	// Services to deploy.
	//
	// Each entry names a service, in a registry or as a local bundle.
	Services []ServiceRef `codec:"services"`

	// Gateway routing configuration.
	//
	// Maps URL path patterns to service IDs. Services without a route still
	// run but do not receive external traffic.
	Gateway Gateway `codec:"gateway"`

	// Named sets of variables.
	//
	// Each environment provides concrete values for parameters declared by
	// services. Which environment to use is selected at build time.
	Envs []Env `codec:"envs,omitempty"`
}

// Returns the service reference with the given ID.
//
// The service must be declared in the blueprint, otherwise nil is returned.
// The returned service is a pointer to the entry in the blueprint's service
// list, so changes to it will be reflected in the blueprint.
func (b *Blueprint) FindService(id string) *ServiceRef {
	for i := range b.Services {
		if b.Services[i].ID == id {
			return &b.Services[i]
		}
	}
	return nil
}

// Appends a service reference to the blueprint's service list.
//
// Adding a service does not start new instances, it only affects the blueprint
// declaration. After a successful addition, the deployer is expected to build
// a new plan and deploy it. The new plan will include the new service and the
// deployer can choose how to reconcile the diff between the previous and new
// plan. The ID must be unique within the blueprint. Returns [ErrServiceExists]
// if a service with the same ID is already registered.
func (b *Blueprint) AddService(service ServiceRef) error {
	if b.FindService(service.ID) != nil {
		return crex.Newf(ErrServiceExists, "service %q is already in the blueprint", service.ID)
	}
	b.Services = append(b.Services, service)
	return nil
}

// Removes the service with the given ID from the blueprint.
//
// Removing a service does not destroy a running instance, it only affects the
// blueprint declaration. After a successful removal, the deployer is expected
// to build a new plan and deploy it. The new plan will no longer include the
// removed service and the deployer can choose how to reconcile the diff between
// the previous and new plan. The ID must exist in the blueprint, otherwise
// [ErrServiceNotFound] is returned.
func (b *Blueprint) RemoveService(id string) error {
	for i, s := range b.Services {
		if s.ID == id {
			b.Services = append(b.Services[:i], b.Services[i+1:]...)
			return nil
		}
	}
	return crex.Newf(ErrServiceNotFound, "service %q is not in the blueprint", id)
}

// Returns the environment with the given ID.
//
// The environment must be declared in the blueprint, otherwise nil is returned.
// The returned [Env] is a pointer to the entry in the blueprint's environment
// list, so changes to it will be reflected in the blueprint.
func (b *Blueprint) FindEnv(id string) *Env {
	for i := range b.Envs {
		if b.Envs[i].ID == id {
			return &b.Envs[i]
		}
	}
	return nil
}

// Appends env to the blueprint's environment list.
//
// Fails with [ErrEnvExists] when the blueprint already has an environment with
// the same ID. env is not validated; [Blueprint.Validate] does that.
func (b *Blueprint) AddEnv(env Env) error {
	if b.FindEnv(env.ID) != nil {
		return crex.Newf(ErrEnvExists, "environment %q is already in the blueprint", env.ID)
	}
	b.Envs = append(b.Envs, env)
	return nil
}

// Removes the environment with the given ID from the blueprint.
//
// Removal only affects the blueprint declaration; any plan built against the
// removed environment remains valid until rebuilt. Returns [ErrEnvNotFound]
// if no environment with that ID is declared.
func (b *Blueprint) RemoveEnv(id string) error {
	for i, e := range b.Envs {
		if e.ID == id {
			b.Envs = append(b.Envs[:i], b.Envs[i+1:]...)
			return nil
		}
	}
	return crex.Newf(ErrEnvNotFound, "environment %q is not in the blueprint", id)
}

// Validates the blueprint configuration.
//
// Service IDs must be unique, and bindings must name services declared in the
// blueprint, each bound by at most one dependency. Every route must reference
// an existing service. Route patterns must be unique. Environment IDs must be
// unique.
func (b *Blueprint) Validate() error {
	ids, err := b.validateAllServices()
	if err != nil {
		return err
	}

	if err := b.validateAllRoutes(ids); err != nil {
		return err
	}

	return b.validateAllEnvs()
}

// Checks that the blueprint can be used on any machine.
//
// A blueprint that is packed or pushed must name every service in a registry.
// A service named by local file works only where that file exists, so it is
// refused with [ErrNotPortable].
func (b *Blueprint) ValidatePortable() error {
	for _, s := range b.Services {
		ref, err := reference.Parse(s.Ref.Ref, string(TypeService))
		if err != nil {
			return crex.AtName(crex.Wrap(ErrInvalidBlueprint, err), "service", s.ID)
		}
		if ref.IsLocal() {
			return crex.Newf(ErrNotPortable, "service %q is named by local file %q, which exists only on this machine", s.ID, ref.LocalPath())
		}
	}
	return nil
}

// Validates all service entries and returns their IDs.
//
// Each service must be valid, no two may have the same ID, each binding must
// name another service declared in the blueprint, and no service may be bound
// by more than one dependency.
func (b *Blueprint) validateAllServices() (map[string]struct{}, error) {
	list := make([]string, len(b.Services))
	for i, s := range b.Services {
		if err := s.Validate(); err != nil {
			return nil, crex.At(crex.Wrap(ErrInvalidBlueprint, err), "service", i+1)
		}
		list[i] = s.ID
	}
	if err := validateServiceIDUniqueness(list); err != nil {
		return nil, crex.Wrap(ErrInvalidBlueprint, err)
	}
	ids := make(map[string]struct{}, len(b.Services))
	for _, s := range b.Services {
		ids[s.ID] = struct{}{}
	}
	for _, s := range b.Services {
		if err := validateAllBindings(s, ids); err != nil {
			return nil, err
		}
	}
	if err := b.validateBoundOnce(); err != nil {
		return nil, err
	}
	return ids, nil
}

// Fails with [ErrInvalidBlueprint] when a binding is invalid ([validateBinding]).
func validateAllBindings(s ServiceRef, ids map[string]struct{}) error {
	for _, name := range slices.Sorted(maps.Keys(s.Bindings)) {
		if err := validateBinding(s, name, ids); err != nil {
			return err
		}
	}
	return nil
}

// Fails with [ErrInvalidBlueprint] when the service's binding for the
// dependency name names a service that is not in ids, or the service itself.
func validateBinding(s ServiceRef, name string, ids map[string]struct{}) error {
	target := s.Bindings[name].Service
	if target == s.ID {
		return crex.Newf(ErrInvalidBlueprint, "service %q binds dependency %q to itself", s.ID, name)
	}
	if _, ok := ids[target]; !ok {
		return crex.Newf(ErrInvalidBlueprint, "service %q binds dependency %q to service %q, which the blueprint does not have", s.ID, name, target)
	}
	return nil
}

// Fails with [ErrInvalidBlueprint] when a service of the blueprint is bound by
// more than one dependency, of the same service or of different ones.
func (b *Blueprint) validateBoundOnce() error {
	boundBy := make(map[string][2]string) // Service ID and dependency name of each service's first binding.
	for _, s := range b.Services {
		for _, name := range slices.Sorted(maps.Keys(s.Bindings)) {
			target := s.Bindings[name].Service
			if first, ok := boundBy[target]; ok {
				return crex.Newf(ErrInvalidBlueprint, "service %q is bound by dependency %q of service %q and by dependency %q of service %q", target, first[1], first[0], name, s.ID)
			}
			boundBy[target] = [2]string{s.ID, name}
		}
	}
	return nil
}

// Validates the gateway and its routes.
//
// The gateway must be individually valid and every route must reference
// a service declared in the blueprint.
func (b *Blueprint) validateAllRoutes(ids map[string]struct{}) error {
	if err := b.Gateway.Validate(); err != nil {
		return crex.Wrap(ErrInvalidBlueprint, err)
	}
	for _, route := range b.Gateway.Routes {
		if _, exists := ids[route.Service]; !exists {
			return crex.Newf(ErrInvalidBlueprint, "route %q names service %q, which the blueprint does not have", route.Pattern, route.Service)
		}
	}
	return nil
}

// Validates all environment entries.
//
// Each environment must be valid on its own, and environment IDs must be unique.
func (b *Blueprint) validateAllEnvs() error {
	envIDs := make(map[string]struct{}, len(b.Envs))
	for i := range b.Envs {
		if err := b.Envs[i].Validate(); err != nil {
			return crex.Wrap(ErrInvalidBlueprint, err)
		}
		if _, exists := envIDs[b.Envs[i].ID]; exists {
			return crex.Newf(ErrInvalidBlueprint, "environment ID %q appears more than once", b.Envs[i].ID)
		}
		envIDs[b.Envs[i].ID] = struct{}{}
	}
	return nil
}
