package bundle

import (
	"github.com/cruciblehq/crux/crex"
)

// One process of a replica.
type Worker struct {
	Name    string  `codec:"name"`              // The worker's name, unique within the replica.
	Profile Profile `codec:"profile,omitempty"` // What the worker's containers may do beyond their baseline; ProfileNone when empty.
}

// Validates the worker's name and profile ([Profile.Validate]).
func (w Worker) Validate() error {
	if err := validateWorkerName(w.Name); err != nil {
		return crex.Wrap(ErrInvalidWorker, err)
	}
	if err := w.Profile.Validate(); err != nil {
		return crex.Wrap(ErrInvalidWorker, err)
	}
	return nil
}
