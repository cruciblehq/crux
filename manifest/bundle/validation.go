package bundle

import (
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest"
)

// Longest replica ID.
//
// Instances use replica IDs in host names, so they fit a DNS label.
const MaxReplicaIDLength = manifest.MaxIDLength

// Checks that s is a slice ID.
//
// Fails with [ErrInvalidSliceID] when it is not.
func validateSliceID(s string) error {
	if !manifest.IsID(s) {
		return crex.Newf(ErrInvalidSliceID, "slice ID %q must be %s", s, manifest.IDRule)
	}
	return nil
}

// Checks that s is a replica ID.
//
// Fails with [ErrInvalidReplicaID] when it is not.
func validateReplicaID(s string) error {
	if len(s) > MaxReplicaIDLength || !manifest.IsID(s) {
		return crex.Newf(ErrInvalidReplicaID, "replica ID %q must be %s", s, manifest.IDRule)
	}
	return nil
}

// Checks that s is a worker name.
//
// Fails with [ErrInvalidWorkerName] when it is not.
func validateWorkerName(s string) error {
	if !manifest.IsID(s) {
		return crex.Newf(ErrInvalidWorkerName, "worker name %q must be %s", s, manifest.IDRule)
	}
	return nil
}
