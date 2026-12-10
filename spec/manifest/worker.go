package manifest

import (
	"github.com/cruciblehq/crux/utils/crex"
)

// One process of a replica.
//
// The spec holds everything specific to the worker's container, such as its
// arguments, user, working directory, and limits.
type Worker struct {
	Name string        `codec:"name"` // Name of the worker, unique within the replica.
	Spec ContainerSpec `codec:"spec"` // Spec of the worker's container.
}

// Validates the worker's name and its container spec.
func (w Worker) Validate() error {
	if err := validateWorkerName(w.Name); err != nil {
		return crex.Wrap(ErrInvalidWorker, err)
	}
	if err := w.Spec.Validate(); err != nil {
		return crex.AtName(crex.Wrap(ErrInvalidWorker, err), "worker", w.Name)
	}
	return nil
}
