package manifest

import (
	"github.com/cruciblehq/utils-go/crex"
)

// One running copy of a service, in the slice that holds it.
//
// The replica's workers are the processes of the service, each in its own
// container. Every worker gets the values of the replica's environment.
type Replica struct {
	ID          string   `codec:"id"`                    // Identifier of the replica, unique in the plan.
	Service     string   `codec:"service"`               // ID of the service the replica runs.
	Environment string   `codec:"environment,omitempty"` // ID of the environment the workers get; empty for none.
	Workers     []Worker `codec:"workers"`               // Processes of the replica, at least one.
}

// Validates the replica on its own.
//
// The ID must be a label, the service must be set, and there must be at least
// one worker. Workers must be valid and have unique names. The entries the
// replica refers to are checked by whoever holds them.
func (r Replica) Validate() error {
	if err := validateReplicaID(r.ID); err != nil {
		return crex.Wrapf(ErrInvalidReplica, err, "replica of service %q", r.Service)
	}
	switch {
	case r.Service == "":
		return crex.Newf(ErrInvalidReplica, "replica %q has no service", r.ID)
	case len(r.Workers) == 0:
		return crex.Newf(ErrInvalidReplica, "replica %q of service %q has no workers", r.ID, r.Service)
	}
	names := make(map[string]bool, len(r.Workers))
	for _, w := range r.Workers {
		if err := w.Validate(); err != nil {
			return crex.Wrapf(ErrInvalidReplica, err, "replica %q of service %q", r.ID, r.Service)
		}
		if names[w.Name] {
			return crex.Newf(ErrInvalidReplica, "worker name %q appears more than once in replica %q of service %q", w.Name, r.ID, r.Service)
		}
		names[w.Name] = true
	}
	return nil
}
