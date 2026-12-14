package agent

import (
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest"
	"github.com/cruciblehq/crux/reference"
)

// Describes a blueprint to create on the instance.
//
// The description carries the slices on the instance's compute, with their
// replicas, and only the services and environments those replicas use. Each
// service is a reference frozen with the digest of its package archive.
// Token is sent only to TokenRegistry, the registry that issued it; pulls
// from any other registry carry no credential.
type BlueprintInfo struct {
	Compute       string                          `codec:"compute"`                  // ID of the compute in the plan the instance runs on.
	Slices        map[string]manifest.Slice       `codec:"slices,omitempty"`         // Slices on the compute, by slice ID.
	Services      []manifest.Ref                  `codec:"services,omitempty"`       // Services the replicas use, each frozen.
	Environments  map[string]manifest.Environment `codec:"environments,omitempty"`   // Environments the replicas use, by environment ID.
	Token         string                          `codec:"token,omitempty"`          // Token for pulling private services; empty for none.
	TokenRegistry string                          `codec:"token_registry,omitempty"` // URL of the registry that issued Token; set exactly when Token is.
}

// State of a blueprint on the instance.
type Blueprint struct {
	ID       manifest.BlueprintID `codec:"id"`       // Identity of the blueprint.
	Started  bool                 `codec:"started"`  // Whether the blueprint is started.
	Replicas []ReplicaState       `codec:"replicas"` // State of each replica, ordered by slice ID.
}

// The blueprints on the instance.
type BlueprintList struct {
	Blueprints []manifest.BlueprintID `codec:"blueprints"` // Blueprints, ordered by name and version.
}

// State of one replica of a blueprint on the instance.
type ReplicaState struct {
	ID      string        `codec:"id"`      // ID of the replica.
	Service string        `codec:"service"` // ID of the service the replica runs.
	Slice   string        `codec:"slice"`   // ID of the slice the replica runs in.
	Workers []WorkerState `codec:"workers"` // State of each worker, in the order the replica declares them.
}

// State of one worker of a replica on the instance.
type WorkerState struct {
	Name     string  `codec:"name"`     // Name of the worker.
	Image    ImageID `codec:"image"`    // Image the worker runs.
	Running  bool    `codec:"running"`  // Whether the worker's main process is running.
	Restarts int     `codec:"restarts"` // Times the agent restarted the worker since the blueprint started.
}

// Returns the identity of the blueprint of plan p, and the description of the
// part of p on the compute with ID compute: its slices, and the services and
// environments their replicas use.
//
// The description carries no token. Services keep the order they have in p.
func BlueprintInfoFor(p *manifest.Plan, compute string) (manifest.BlueprintID, BlueprintInfo) {
	info := BlueprintInfo{
		Compute:      compute,
		Slices:       make(map[string]manifest.Slice),
		Environments: make(map[string]manifest.Environment),
	}
	used := make(map[string]bool)
	for id, s := range p.Slices {
		if s.Compute != compute {
			continue
		}
		info.Slices[id] = s
		for _, r := range s.Replicas {
			used[r.Service] = true
			if env, ok := p.Environments[r.Environment]; ok {
				info.Environments[r.Environment] = env
			}
		}
	}
	for _, s := range p.Services {
		if used[s.ID] {
			info.Services = append(info.Services, s)
		}
	}
	return p.BlueprintID(), info
}

// Validates the description.
//
// The compute must be set. Every slice must be on the compute and valid
// ([manifest.ValidateSlices]). The services must be valid
// ([manifest.ValidateServices]), and each must be frozen, so the instance
// knows the exact archive to get. A token needs the registry that issued it,
// and that registry needs a token.
func (b BlueprintInfo) Validate() error {
	if b.Compute == "" {
		return crex.Newf(ErrInvalidBlueprintInfo, "blueprint has no compute")
	}
	if _, err := b.Issuer(); err != nil {
		return err
	}
	for id, s := range b.Slices {
		if s.Compute != b.Compute {
			return crex.Newf(ErrInvalidBlueprintInfo, "slice %q is on compute %q, not on compute %q", id, s.Compute, b.Compute)
		}
	}
	if err := manifest.ValidateServices(b.Services); err != nil {
		return crex.Wrap(ErrInvalidBlueprintInfo, err)
	}
	for _, s := range b.Services {
		ref, err := reference.Parse(s.Ref, string(manifest.TypeService))
		if err != nil {
			return crex.AtName(crex.Wrap(ErrInvalidBlueprintInfo, err), "service", s.ID)
		}
		if !ref.IsFrozen() {
			return crex.Newf(ErrInvalidBlueprintInfo, "service %q has no digest for the instance to get its archive by", s.ID)
		}
	}
	if err := manifest.ValidateSlices(b.Slices, b.Services, b.Environments); err != nil {
		return crex.Wrap(ErrInvalidBlueprintInfo, err)
	}
	return nil
}

// Returns the registry that issued the token, or the zero registry when the
// description has no token.
//
// Returns an error wrapping [ErrInvalidBlueprintInfo] when only one of Token
// and TokenRegistry is set, or TokenRegistry is not a registry URL.
func (b BlueprintInfo) Issuer() (reference.Registry, error) {
	switch {
	case b.Token == "" && b.TokenRegistry == "":
		return reference.Registry{}, nil
	case b.Token == "":
		return reference.Registry{}, crex.Newf(ErrInvalidBlueprintInfo, "blueprint names registry %q for a token but has no token", b.TokenRegistry)
	case b.TokenRegistry == "":
		return reference.Registry{}, crex.Newf(ErrInvalidBlueprintInfo, "blueprint has a token but not the registry that issued it")
	}
	reg, err := reference.ParseRegistry(b.TokenRegistry)
	if err != nil {
		return reference.Registry{}, crex.Wrap(ErrInvalidBlueprintInfo, err)
	}
	return reg, nil
}
