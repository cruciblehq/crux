package bundle

import (
	"maps"
	"slices"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest"
)

// Current plan format version.
const PlanVersion = 0

// A compiled version of a blueprint.
//
// crux compiles blueprints into plans: the compute to provision, and the slices
// set aside on each compute with the replicas that run in them. Each instance
// receives only the slices on its compute. Environments and slices are lookup
// tables keyed by ID. Replicas refer to services and environments by ID, and
// slices refer to compute by ID. Each service is a reference with arguments,
// frozen with its bundle's digest. Each service also carries what the network
// between services is built from: the ports it serves, and the binding of each
// of its dependencies.
type Plan struct {
	Version        int                     `codec:"version"`            // Version of the plan format.
	Blueprint      manifest.Resource       `codec:"blueprint"`          // Blueprint the plan was compiled from.
	Services       []Service               `codec:"services,omitempty"` // Services, each with a unique ID.
	Infrastructure Infrastructure          `codec:"infrastructure"`     // Compute to provision.
	Envs           map[string]manifest.Env `codec:"envs,omitempty"`     // Environments, by environment ID.
	Slices         map[string]Slice        `codec:"slices,omitempty"`   // Slices with their replicas, by slice ID.
	Gateway        manifest.Gateway        `codec:"gateway"`            // Gateway routing configuration.
}

// Validates the plan.
//
// The blueprint must be a valid resource, and its name and version must form a
// valid [BlueprintID], so the version is in canonical form. The version must
// match [PlanVersion]. The services must be valid ([ValidateAllServices]).
// Compute and environments are validated individually. The slices must be valid
// ([ValidateAllSlices]) and each must be on compute of the plan. The gateway
// is validated, and each route must name a service of the plan. Each binding
// must name a service of the plan and ports that service has.
func (p *Plan) Validate() error {
	if p.Version != PlanVersion {
		return crex.Newf(ErrInvalidPlan, "plan version %d is not supported", p.Version)
	}

	if err := p.Blueprint.Validate(); err != nil {
		return crex.Wrap(ErrInvalidPlan, err)
	}
	if p.Blueprint.Type != manifest.TypeBlueprint {
		return crex.Newf(ErrInvalidPlan, "plan was compiled from a %s where a %s is expected", p.Blueprint.Type, manifest.TypeBlueprint)
	}
	if err := p.BlueprintID().Validate(); err != nil {
		return crex.Wrap(ErrInvalidPlan, err)
	}

	if err := ValidateAllServices(p.Services); err != nil {
		return crex.Wrap(ErrInvalidPlan, err)
	}

	if err := p.Infrastructure.Validate(); err != nil {
		return crex.Wrap(ErrInvalidPlan, err)
	}

	for _, e := range p.Envs {
		if err := e.Validate(); err != nil {
			return crex.Wrap(ErrInvalidPlan, err)
		}
	}

	if err := ValidateAllSlices(p.Slices, p.Services, p.Envs); err != nil {
		return crex.Wrap(ErrInvalidPlan, err)
	}

	if err := p.Gateway.Validate(); err != nil {
		return crex.Wrap(ErrInvalidPlan, err)
	}

	if err := p.validateAllReferences(); err != nil {
		return err
	}
	return p.validateAllBindings()
}

// Checks that each slice is on compute of the plan, and that each route names
// a service of the plan.
func (p *Plan) validateAllReferences() error {
	for id, s := range p.Slices {
		if _, ok := p.Infrastructure.Compute[s.Compute]; !ok {
			return crex.Newf(ErrInvalidPlan, "slice %q is on compute %q, which the plan does not have", id, s.Compute)
		}
	}
	for _, r := range p.Gateway.Routes {
		if p.findService(r.Service) == nil {
			return crex.Newf(ErrInvalidPlan, "route %q names service %q, which the plan does not have", r.Pattern, r.Service)
		}
	}
	return nil
}

// Returns the service of the plan with the given id, or nil when the plan
// does not have it.
func (p *Plan) findService(id string) *Service {
	for i := range p.Services {
		if p.Services[i].ID == id {
			return &p.Services[i]
		}
	}
	return nil
}

// Checks that each binding of each service is to a service of the plan, and
// names only ports that service has.
func (p *Plan) validateAllBindings() error {
	for _, s := range p.Services {
		for _, name := range slices.Sorted(maps.Keys(s.Bindings)) {
			if err := p.validateBinding(s.Bindings[name]); err != nil {
				return crex.AtName(crex.AtName(err, "dependency", name), "service", s.ID)
			}
		}
	}
	return nil
}

// Checks that b names a service of the plan, and only ports that service has.
func (p *Plan) validateBinding(b Binding) error {
	target := p.findService(b.Service)
	if target == nil {
		return crex.Newf(ErrInvalidPlan, "the dependency is bound to service %q, which the plan does not have", b.Service)
	}
	for _, name := range b.Ports {
		if _, ok := target.Ingress[name]; !ok {
			return crex.Newf(ErrInvalidPlan, "service %q has no port %q", b.Service, name)
		}
	}
	return nil
}

// Identifies the blueprint version the plan was compiled from.
func (p *Plan) BlueprintID() BlueprintID {
	return BlueprintID{
		Name:    p.Blueprint.Name,
		Version: p.Blueprint.Version,
	}
}
