package manifest

import (
	"github.com/cruciblehq/crux/utils/crex"
)

// Resources set aside on a compute, and the replicas that run in them.
//
// At runtime, a slice is a cgroup that the workers of its replicas join. For
// now a slice names only its compute; resource limits come with the resource
// requirements of services.
type Slice struct {
	Compute  string    `codec:"compute"`  // ID of the compute the slice is on.
	Replicas []Replica `codec:"replicas"` // Replicas that run in the slice.
}

// Checks slices against the services and environments their replicas use.
//
// Slice IDs must be labels, since instances name the cgroup of a slice after
// its ID. Every slice must name its compute and hold at least one replica.
// Replicas must be valid, have unique IDs, and refer to existing services and
// environments.
func ValidateSlices(slices map[string]Slice, services []Ref, environments map[string]Environment) error {
	serviceIDs := make(map[string]bool, len(services))
	for _, s := range services {
		serviceIDs[s.ID] = true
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
			if err := validateReplicaRefs(id, r, serviceIDs, environments); err != nil {
				return crex.Wrap(ErrInvalidSlice, err)
			}
		}
	}
	return nil
}

// Checks that replica r in the slice with ID slice refers to an existing
// service and, when it names one, an existing environment.
//
// serviceIDs holds the IDs of the existing services.
func validateReplicaRefs(slice string, r Replica, serviceIDs map[string]bool, environments map[string]Environment) error {
	if !serviceIDs[r.Service] {
		return crex.Newf(ErrInvalidReplica, "replica %q in slice %q refers to service %q, which does not exist", r.ID, slice, r.Service)
	}
	if r.Environment == "" {
		return nil
	}
	if _, ok := environments[r.Environment]; !ok {
		return crex.Newf(ErrInvalidReplica, "replica %q of service %q uses environment %q, which does not exist", r.ID, r.Service, r.Environment)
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
