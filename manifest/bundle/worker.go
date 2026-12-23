package bundle

import (
	"github.com/cruciblehq/crux/crex"
)

// One process of a replica.
type Worker struct {
	Name string `codec:"name"` // The worker's name, unique within the replica.
}

// Validates the worker's name.
func (w Worker) Validate() error {
	if err := validateWorkerName(w.Name); err != nil {
		return crex.Wrap(ErrInvalidWorker, err)
	}
	return nil
}
