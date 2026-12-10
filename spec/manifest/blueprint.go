package manifest

import (
	"github.com/cruciblehq/crux/spec/reference"
	"github.com/cruciblehq/crux/utils/crex"
)

// A blueprint model.
//
// A blueprint declares which services should be deployed together and how
// they are composed and exposed. Building a blueprint resolves service
// references and configuration, producing a deployment plan as output.
type Blueprint struct {

	// Services to deploy.
	//
	// Each entry names a service, in a registry or as a local package archive.
	// Services carry only an ID and a reference; the service manifest provides
	// the remaining configuration.
	Services []Ref `codec:"services"`

	// Gateway routing configuration.
	//
	// Maps URL path patterns to service IDs. Services without a route
	// still run but do not receive external traffic.
	Gateway Gateway `codec:"gateway"`

	// Named environment variable sets.
	//
	// Each environment provides concrete values for parameters declared by
	// services. Which environment to use is selected at build time.
	Environments []Environment `codec:"environments,omitempty"`
}

// Returns the service ref with the given ID.
//
// The service must be declared in the blueprint, otherwise nil is returned.
// The returned ref is a pointer to the entry in the blueprint's service list,
// so changes to it will be reflected in the blueprint.
func (b *Blueprint) Service(id string) *Ref {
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
func (b *Blueprint) AddService(ref Ref) error {
	if b.Service(ref.ID) != nil {
		return crex.Newf(ErrServiceExists, "service %q is already in the blueprint", ref.ID)
	}
	b.Services = append(b.Services, ref)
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
// The returned environment is a pointer to the entry in the blueprint's
// environment list, so changes to it will be reflected in the blueprint.
func (b *Blueprint) Environment(id string) *Environment {
	for i := range b.Environments {
		if b.Environments[i].ID == id {
			return &b.Environments[i]
		}
	}
	return nil
}

// Appends an environment to the blueprint.
//
// Environment IDs are selected at build time to provide concrete values for
// the parameters declared by services. The ID must be unique within the
// blueprint. Returns [ErrEnvironmentExists] if an environment with the same ID
// is already declared.
func (b *Blueprint) AddEnvironment(env Environment) error {
	if b.Environment(env.ID) != nil {
		return crex.Newf(ErrEnvironmentExists, "environment %q is already in the blueprint", env.ID)
	}
	b.Environments = append(b.Environments, env)
	return nil
}

// Removes the environment with the given ID from the blueprint.
//
// Removal only affects the blueprint declaration; any plan built against the
// removed environment remains valid until rebuilt. Returns [ErrEnvironmentNotFound]
// if no environment with that ID is declared.
func (b *Blueprint) RemoveEnvironment(id string) error {
	for i, e := range b.Environments {
		if e.ID == id {
			b.Environments = append(b.Environments[:i], b.Environments[i+1:]...)
			return nil
		}
	}
	return crex.Newf(ErrEnvironmentNotFound, "environment %q is not in the blueprint", id)
}

// Validates the blueprint configuration.
//
// Service IDs must be unique. Every route must reference an existing service.
// Route patterns must be unique. Environment IDs must be unique.
func (b *Blueprint) Validate() error {
	ids, err := b.validateServices()
	if err != nil {
		return err
	}

	if err := b.validateRoutes(ids); err != nil {
		return err
	}

	return b.validateEnvironments()
}

// Checks that the blueprint can be used on any machine.
//
// A blueprint that is packed or pushed must name every service in a registry.
// A service named by local file works only where that file exists, so it is
// refused with an error wrapping [ErrNotPortable].
func (b *Blueprint) ValidatePortable() error {
	for _, s := range b.Services {
		ref, err := reference.Parse(s.Ref, string(TypeService))
		if err != nil {
			return crex.AtName(crex.Wrap(ErrInvalidBlueprint, err), "service", s.ID)
		}
		if ref.IsLocal() {
			return crex.Newf(ErrNotPortable, "service %q is named by local file %q, which exists only on this machine", s.ID, ref.LocalPath())
		}
	}
	return nil
}

// Validates all service entries ([ValidateServices]) and returns their IDs.
func (b *Blueprint) validateServices() (map[string]struct{}, error) {
	if err := ValidateServices(b.Services); err != nil {
		return nil, crex.Wrap(ErrInvalidBlueprint, err)
	}
	ids := make(map[string]struct{}, len(b.Services))
	for _, s := range b.Services {
		ids[s.ID] = struct{}{}
	}
	return ids, nil
}

// Validates the gateway and its routes.
//
// The gateway must be individually valid and every route must reference
// a service declared in the blueprint.
func (b *Blueprint) validateRoutes(ids map[string]struct{}) error {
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
// Each environment must be valid on its own, and environment IDs must be
// unique.
func (b *Blueprint) validateEnvironments() error {
	envIDs := make(map[string]struct{}, len(b.Environments))
	for i := range b.Environments {
		if err := b.Environments[i].Validate(); err != nil {
			return crex.Wrap(ErrInvalidBlueprint, err)
		}
		if _, exists := envIDs[b.Environments[i].ID]; exists {
			return crex.Newf(ErrInvalidBlueprint, "environment ID %q appears more than once", b.Environments[i].ID)
		}
		envIDs[b.Environments[i].ID] = struct{}{}
	}
	return nil
}
