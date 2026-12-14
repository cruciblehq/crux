package manifest

import (
	"slices"

	"github.com/cruciblehq/crux/utils/crex"
)

// Current plan format version.
const PlanVersion = 0

// A compiled version of a blueprint.
//
// crux compiles one version of a blueprint into a plan: the compute to
// provision, and the slices set aside on each compute with the replicas
// that run in them. Each instance receives only the slices on its compute.
// Environments and Slices are lookup tables keyed by ID. Replicas refer to
// services and environments by ID, and slices refer to compute by ID. Each
// service is a ref with its arguments. Its reference is in a registry or to a
// local package archive, frozen with the digest of its package archive once
// crux has it.
type Plan struct {
	Version        int                    `codec:"version"`                // Version of the plan format.
	Resource       Resource               `codec:"resource"`               // Blueprint the plan was compiled from.
	Services       []Ref                  `codec:"services,omitempty"`     // Services, each with a unique ID.
	Infrastructure Infrastructure         `codec:"infrastructure"`         // Compute and its networks.
	Environments   map[string]Environment `codec:"environments,omitempty"` // Environments, by environment ID.
	Slices         map[string]Slice       `codec:"slices,omitempty"`       // Slices with their replicas, by slice ID.
	Gateway        Gateway                `codec:"gateway"`                // Gateway routing configuration.
}

// Validates the plan.
//
// The version must match [PlanVersion]. The resource must be a valid blueprint,
// and its name and version must form a valid [BlueprintID], so the version is
// in canonical form. The services must be valid ([ValidateServices]). Compute,
// networks, and environments are validated individually. The slices must be
// valid ([ValidateSlices]) and each must be on compute of the plan. The gateway
// is validated last, and each route must name a service of the plan.
func (p *Plan) Validate() error {
	if p.Version != PlanVersion {
		return crex.Newf(ErrInvalidPlan, "plan version %d is not supported", p.Version)
	}

	if err := p.Resource.Validate(); err != nil {
		return crex.Wrap(ErrInvalidPlan, err)
	}
	if p.Resource.Type != TypeBlueprint {
		return crex.Newf(ErrInvalidPlan, "plan was compiled from a %s where a %s is expected", p.Resource.Type, TypeBlueprint)
	}
	if err := p.BlueprintID().Validate(); err != nil {
		return crex.Wrap(ErrInvalidPlan, err)
	}

	if err := ValidateServices(p.Services); err != nil {
		return crex.Wrap(ErrInvalidPlan, err)
	}

	if err := p.Infrastructure.Validate(); err != nil {
		return crex.Wrap(ErrInvalidPlan, err)
	}

	for _, e := range p.Environments {
		if err := e.Validate(); err != nil {
			return crex.Wrap(ErrInvalidPlan, err)
		}
	}

	if err := ValidateSlices(p.Slices, p.Services, p.Environments); err != nil {
		return crex.Wrap(ErrInvalidPlan, err)
	}

	if err := p.Gateway.Validate(); err != nil {
		return crex.Wrap(ErrInvalidPlan, err)
	}

	return p.validateReferences()
}

// Checks that each slice is on compute of the plan, and that each route names
// a service of the plan.
func (p *Plan) validateReferences() error {
	for id, s := range p.Slices {
		if _, ok := p.Infrastructure.Compute[s.Compute]; !ok {
			return crex.Newf(ErrInvalidPlan, "slice %q is on compute %q, which the plan does not have", id, s.Compute)
		}
	}
	for _, r := range p.Gateway.Routes {
		if !slices.ContainsFunc(p.Services, func(s Ref) bool { return s.ID == r.Service }) {
			return crex.Newf(ErrInvalidPlan, "route %q names service %q, which the plan does not have", r.Pattern, r.Service)
		}
	}
	return nil
}

// Identifies the blueprint version the plan was compiled from.
func (p *Plan) BlueprintID() BlueprintID {
	return BlueprintID{
		Name:    p.Resource.Name,
		Version: p.Resource.Version,
	}
}
