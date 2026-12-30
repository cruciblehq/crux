package agent

import (
	"github.com/cruciblehq/crux/companion"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest"
	"github.com/cruciblehq/crux/manifest/bundle"
	"github.com/cruciblehq/crux/reference"
)

// Describes a blueprint to create on the instance.
//
// The description carries the slices on the instance's compute, with their
// replicas, and only the services and environments those replicas use. Each
// service is a reference frozen with its bundle's digest. Token is sent only to
// TokenRegistry, the registry that issued it; pulls from any other registry
// carry no credential.
type BlueprintInfo struct {
	Compute       string                  `codec:"compute"`                  // ID of the compute in the plan the instance runs on.
	Slices        map[string]bundle.Slice `codec:"slices,omitempty"`         // Slices on the compute, by slice ID.
	Services      []bundle.Service        `codec:"services,omitempty"`       // Services the replicas use, each frozen.
	Envs          map[string]manifest.Env `codec:"envs,omitempty"`           // Environments the replicas use, by environment ID.
	Token         string                  `codec:"token,omitempty"`          // Token for pulling private services; empty for none.
	TokenRegistry string                  `codec:"token_registry,omitempty"` // URL of the registry that issued Token; set exactly when Token is.
}

// A blueprint's state on the instance.
type Blueprint struct {
	ID       bundle.BlueprintID `codec:"id"`       // The blueprint's identity.
	Running  bool               `codec:"running"`  // Whether the blueprint is running.
	Replicas []ReplicaState     `codec:"replicas"` // Each replica's state, ordered by slice ID.
}

// The blueprints on the instance.
type BlueprintList struct {
	Blueprints []bundle.BlueprintID `codec:"blueprints"` // Blueprints, ordered by name and version.
}

// State of one replica of a blueprint on the instance.
type ReplicaState struct {
	ID      string        `codec:"id"`      // The replica's ID.
	Service string        `codec:"service"` // ID of the service the replica runs.
	Slice   string        `codec:"slice"`   // ID of the slice the replica runs in.
	Workers []WorkerState `codec:"workers"` // Each worker's state, in the order the replica declares them.
}

// State of one worker of a replica on the instance.
//
// The process and the worker's intent are kept apart. Running says whether
// the main process runs, as the agent observes it. Readiness is what the
// worker reported about serving since its container last started.
type WorkerState struct {
	Name      string                         `codec:"name"`      // The worker's name.
	Image     ImageID                        `codec:"image"`     // Image the worker runs.
	Running   bool                           `codec:"running"`   // Whether the worker's main process is running.
	Readiness companion.WorkerReadinessState `codec:"readiness"` // What the worker reported about serving; starting until it reports.
	Restarts  int                            `codec:"restarts"`  // Times the agent restarted the worker since the blueprint started.
}

// Checks the blueprint's state.
//
// ID must be valid ([bundle.BlueprintID.Validate]), and so must each replica
// ([ReplicaState.Validate]). Fails with [ErrInvalidBlueprint].
func (b Blueprint) Validate() error {
	if err := b.ID.Validate(); err != nil {
		return crex.Wrap(ErrInvalidBlueprint, err)
	}
	for _, r := range b.Replicas {
		if err := r.Validate(); err != nil {
			return crex.Wrap(ErrInvalidBlueprint, err)
		}
	}
	return nil
}

// Checks the list.
//
// Each blueprint's identity must be valid ([bundle.BlueprintID.Validate]).
// Fails with [ErrInvalidBlueprintList].
func (l BlueprintList) Validate() error {
	for _, id := range l.Blueprints {
		if err := id.Validate(); err != nil {
			return crex.Wrap(ErrInvalidBlueprintList, err)
		}
	}
	return nil
}

// Checks the replica's state.
//
// ID, Service, and Slice must not be empty, and each worker must be valid
// ([WorkerState.Validate]). Fails with [ErrInvalidReplicaState].
func (r ReplicaState) Validate() error {
	if r.ID == "" {
		return crex.Newf(ErrInvalidReplicaState, "the replica has no ID")
	}
	if r.Service == "" {
		return crex.Newf(ErrInvalidReplicaState, "replica %q has no service", r.ID)
	}
	if r.Slice == "" {
		return crex.Newf(ErrInvalidReplicaState, "replica %q has no slice", r.ID)
	}
	for _, w := range r.Workers {
		if err := w.Validate(); err != nil {
			return crex.Wrap(ErrInvalidReplicaState, err)
		}
	}
	return nil
}

// Checks the worker's state.
//
// Name and Image must not be empty, Readiness must be a state defined by the
// worker protocol ([companion.WorkerReadinessState.Validate]), and Restarts
// must not be negative. Fails with [ErrInvalidWorkerState].
func (w WorkerState) Validate() error {
	if w.Name == "" {
		return crex.Newf(ErrInvalidWorkerState, "the worker has no name")
	}
	if w.Image == "" {
		return crex.Newf(ErrInvalidWorkerState, "worker %q has no image", w.Name)
	}
	if err := w.Readiness.Validate(); err != nil {
		return crex.Wrap(ErrInvalidWorkerState, err)
	}
	if w.Restarts < 0 {
		return crex.Newf(ErrInvalidWorkerState, "worker %q has a negative number of restarts", w.Name)
	}
	return nil
}

// Returns the identity of plan p's blueprint, and the description of the
// part of p on the compute with ID compute: its slices, and the services
// and environments their replicas use.
//
// The description carries no token. Services keep the order they have in p.
// p and the description must be valid. Fails with [bundle.ErrInvalidPlan]
// or [ErrInvalidBlueprintInfo].
func BlueprintInfoFor(p *bundle.Plan, compute string) (bundle.BlueprintID, BlueprintInfo, error) {
	if err := p.Validate(); err != nil {
		return bundle.BlueprintID{}, BlueprintInfo{}, err
	}
	info := BlueprintInfo{
		Compute: compute,
		Slices:  make(map[string]bundle.Slice),
		Envs:    make(map[string]manifest.Env),
	}
	used := make(map[string]bool)
	for id, s := range p.Slices {
		if s.Compute != compute {
			continue
		}
		info.Slices[id] = s
		for _, r := range s.Replicas {
			used[r.Service] = true
			if env, ok := p.Envs[r.Env]; ok {
				info.Envs[r.Env] = env
			}
		}
	}
	for _, s := range p.Services {
		if used[s.ID] {
			info.Services = append(info.Services, s)
		}
	}
	if err := info.Validate(); err != nil {
		return bundle.BlueprintID{}, BlueprintInfo{}, err
	}
	return p.BlueprintID(), info, nil
}

// Validates the description.
//
// Every slice must be on the compute and valid ([bundle.ValidateAllSlices]).
// Each service must be valid ([bundle.ValidateAllServices]), which requires its
// reference to be frozen, so the instance knows the exact archive to get. Every
// binding must name only ports its service has. The compute must be set. A
// token needs the registry that issued it, and that registry needs a token.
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
	if err := bundle.ValidateAllServices(b.Services); err != nil {
		return crex.Wrap(ErrInvalidBlueprintInfo, err)
	}
	if err := bundle.ValidateAllSlices(b.Slices, b.Services, b.Envs); err != nil {
		return crex.Wrap(ErrInvalidBlueprintInfo, err)
	}
	return b.validateAllBindings()
}

// Checks that every binding names only ports its service has.
//
// A binding to a service on another compute can't be checked here, since the
// description only holds the services that run on this compute.
func (b BlueprintInfo) validateAllBindings() error {
	byID := make(map[string]bundle.Service, len(b.Services))
	for _, s := range b.Services {
		byID[s.ID] = s
	}
	for _, s := range b.Services {
		for name, binding := range s.Bindings {
			target, ok := byID[binding.Service]
			if !ok {
				continue
			}
			if err := binding.ValidatePorts(target); err != nil {
				return crex.AtName(crex.AtName(crex.Wrap(ErrInvalidBlueprintInfo, err), "dependency", name), "service", s.ID)
			}
		}
	}
	return nil
}

// Returns the registry that issued the token, or the zero registry when the
// description has no token.
//
// Fails with [ErrInvalidBlueprintInfo] when only one of Token and TokenRegistry
// is set, or TokenRegistry is not a registry URL.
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
