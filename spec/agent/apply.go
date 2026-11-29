package agent

import (
	"github.com/cruciblehq/spec/manifest"
	"github.com/cruciblehq/spec/reference"
	"github.com/cruciblehq/utils-go/crex"
)

// Requests that the agent run the slices of a blueprint on its compute.
//
// The request carries the slices on the instance's compute, with their
// replicas, and only the services and environments those replicas use. Each
// service is a reference frozen with the digest of its package archive. The
// agent gets the image of every service it is missing: it pulls a service in a
// registry itself, and finds a local resource among the archives imported
// with [Agent.ImportPackage]. Token is sent only to TokenRegistry,
// the registry that issued it; pulls from any other registry carry no
// credential. Applying the same request again does nothing.
type ApplyRequest struct {
	Blueprint     manifest.BlueprintID            `codec:"blueprint"`                // Blueprint the slices belong to.
	Compute       string                          `codec:"compute"`                  // ID of the compute in the plan the instance runs on.
	Slices        map[string]manifest.Slice       `codec:"slices,omitempty"`         // Slices on the compute, by slice ID.
	Services      []manifest.Ref                  `codec:"services,omitempty"`       // Services the replicas use, each frozen.
	Environments  map[string]manifest.Environment `codec:"environments,omitempty"`   // Environments the replicas use, by environment ID.
	Token         string                          `codec:"token,omitempty"`          // Launch token for pulling private services; empty for none.
	TokenRegistry string                          `codec:"token_registry,omitempty"` // URL of the registry that issued Token; set exactly when Token is.
}

// Validates the request.
//
// The blueprint must be valid and the compute set. Every slice must be on the
// compute and valid ([manifest.ValidateSlices]). The services must be valid
// ([manifest.ValidateServices]), and each must be frozen, so the instance
// knows the exact archive to get. A token needs the registry that issued it,
// and that registry needs a token.
func (r ApplyRequest) Validate() error {
	if err := r.Blueprint.Validate(); err != nil {
		return crex.Wrap(ErrInvalidApply, err)
	}
	if r.Compute == "" {
		return crex.Newf(ErrInvalidApply, "request to apply blueprint %q has no compute", r.Blueprint)
	}
	if _, err := r.Issuer(); err != nil {
		return err
	}
	for id, s := range r.Slices {
		if s.Compute != r.Compute {
			return crex.Newf(ErrInvalidApply, "slice %q is on compute %q, not on compute %q", id, s.Compute, r.Compute)
		}
	}
	if err := manifest.ValidateServices(r.Services); err != nil {
		return crex.Wrap(ErrInvalidApply, err)
	}
	for _, s := range r.Services {
		ref, err := reference.Parse(s.Ref, string(manifest.TypeService))
		if err != nil {
			return crex.Wrapf(ErrInvalidApply, err, "service %q", s.ID)
		}
		if !ref.IsFrozen() {
			return crex.Newf(ErrInvalidApply, "service %q has no digest for the instance to get its archive by", s.ID)
		}
	}
	if err := manifest.ValidateSlices(r.Slices, r.Services, r.Environments); err != nil {
		return crex.Wrap(ErrInvalidApply, err)
	}
	return nil
}

// Returns the request that applies the part of plan p on the compute with ID
// compute: its slices, and the services and environments their replicas use.
//
// The request carries no token. Services keep the order they have in p.
func ApplyRequestFor(p *manifest.Plan, compute string) ApplyRequest {
	req := ApplyRequest{
		Blueprint:    p.BlueprintID(),
		Compute:      compute,
		Slices:       make(map[string]manifest.Slice),
		Environments: make(map[string]manifest.Environment),
	}
	used := make(map[string]bool)
	for id, s := range p.Slices {
		if s.Compute != compute {
			continue
		}
		req.Slices[id] = s
		for _, r := range s.Replicas {
			used[r.Service] = true
			if env, ok := p.Environments[r.Environment]; ok {
				req.Environments[r.Environment] = env
			}
		}
	}
	for _, s := range p.Services {
		if used[s.ID] {
			req.Services = append(req.Services, s)
		}
	}
	return req
}

// Returns the registry that issued the token, or the zero registry when the
// request has no token.
//
// Returns an error wrapping [ErrInvalidApply] when only one of Token and
// TokenRegistry is set, or TokenRegistry is not a registry URL.
func (r ApplyRequest) Issuer() (reference.Registry, error) {
	switch {
	case r.Token == "" && r.TokenRegistry == "":
		return reference.Registry{}, nil
	case r.Token == "":
		return reference.Registry{}, crex.Newf(ErrInvalidApply, "request to apply blueprint %q names registry %q for a token but has no token", r.Blueprint, r.TokenRegistry)
	case r.TokenRegistry == "":
		return reference.Registry{}, crex.Newf(ErrInvalidApply, "request to apply blueprint %q has a token but not the registry that issued it", r.Blueprint)
	}
	reg, err := reference.ParseRegistry(r.TokenRegistry)
	if err != nil {
		return reference.Registry{}, crex.Wrap(ErrInvalidApply, err)
	}
	return reg, nil
}

// Confirms that the agent runs the slices of a blueprint.
type ApplyResponse struct {
}
