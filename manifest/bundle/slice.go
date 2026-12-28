package bundle

import (
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest"
)

// Resources set aside on a compute, and the replicas that run in them.
//
// At runtime, a slice is a cgroup that its replicas' workers join.
type Slice struct {
	Compute  string    `codec:"compute"`  // ID of the compute the slice is on.
	Replicas []Replica `codec:"replicas"` // Replicas that run in the slice.
}

// Checks slices against the services and environments their replicas use.
//
// Slice IDs must be labels, since instances name a slice's cgroup after its ID.
// Every slice must name its compute and hold at least one replica. Replicas
// must be valid, have unique IDs, and refer to existing services and environments.
func ValidateAllSlices(slices map[string]Slice, services []Service, envs map[string]manifest.Env) error {
	byID := make(map[string]Service, len(services))
	for _, s := range services {
		byID[s.ID] = s
	}
	replicaIDs := make(map[string]bool)
	for id, s := range slices {
		if err := s.validate(id); err != nil {
			return err
		}
		for _, r := range s.Replicas {
			if replicaIDs[r.ID] {
				return crex.Newf(ErrInvalidSlice, "replica ID %q appears more than once", r.ID)
			}
			replicaIDs[r.ID] = true
			if err := validateAllReplicaRefs(id, r, byID, envs); err != nil {
				return crex.Wrap(ErrInvalidSlice, err)
			}
		}
	}
	return nil
}

// Checks that a replica refers to a service that exists, and to an environment
// that exists when it names one.
//
// It also checks that a replica of a service with ports has exactly one
// worker. That worker serves the ports, so with several workers it would not
// be clear which one does.
func validateAllReplicaRefs(slice string, r Replica, byID map[string]Service, envs map[string]manifest.Env) error {
	service, ok := byID[r.Service]
	if !ok {
		return crex.Newf(ErrInvalidReplica, "replica %q in slice %q refers to service %q, which does not exist", r.ID, slice, r.Service)
	}
	if len(service.Ingress) > 0 && len(r.Workers) != 1 {
		return crex.Newf(ErrInvalidReplica, "replica %q of service %q has %d workers, but a replica of a service with ports has one, which serves them", r.ID, r.Service, crex.Safe(len(r.Workers)))
	}
	if r.Env == "" {
		return nil
	}
	if _, ok := envs[r.Env]; !ok {
		return crex.Newf(ErrInvalidReplica, "replica %q of service %q uses environment %q, which does not exist", r.ID, r.Service, r.Env)
	}
	return nil
}

// Checks the slice on its own: its ID id is a label, it names its compute,
// and it holds at least one replica, each valid.
func (s Slice) validate(id string) error {
	if err := validateSliceID(id); err != nil {
		return crex.Wrap(ErrInvalidSlice, err)
	}
	switch {
	case s.Compute == "":
		return crex.Newf(ErrInvalidSlice, "slice %q has no compute", id)
	case len(s.Replicas) == 0:
		return crex.Newf(ErrInvalidSlice, "slice %q has no replicas", id)
	}
	for _, r := range s.Replicas {
		if err := r.Validate(); err != nil {
			return crex.AtName(crex.Wrap(ErrInvalidSlice, err), "slice", id)
		}
	}
	return nil
}
