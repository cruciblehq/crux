package manifest

import "github.com/cruciblehq/crux/utils/crex"

// Current state format version.
const StateVersion = 0

// Represents the current state of a deployment.
//
// Holds what resources have been deployed and the identifiers their provider
// assigned. The executor writes the state after each provisioning step and
// reads it back during updates and teardowns. The state is the single source
// of truth for what exists on the provider.
type State struct {
	Version   int              `codec:"version"`             // Version of the state format.
	Instances []InstanceRecord `codec:"instances,omitempty"` // Instances booted on the plan's compute.
	Volumes   []VolumeRecord   `codec:"volumes,omitempty"`   // Volumes the provider created.
}

// Instance booted on provisioned compute.
type InstanceRecord struct {
	ID       string `codec:"id"`       // Identifier the provider assigned.
	Image    string `codec:"image"`    // Machine image the instance was booted from.
	Provider string `codec:"provider"` // Provider type (e.g. "local", "aws").
	Compute  string `codec:"compute"`  // Plan compute ID the instance runs on.
}

// Volume the provider created.
type VolumeRecord struct {
	ID       string `codec:"id"`                 // Volume identifier the provider assigned.
	Instance string `codec:"instance,omitempty"` // Instance the volume is attached to; empty if detached.
	Size     int    `codec:"size,omitempty"`     // Allocated capacity in MiB.
	Service  string `codec:"service"`            // Plan service ID this volume belongs to.
}

// Validates the state.
//
// The version must match [StateVersion]. Instances and volumes are validated
// for required fields.
func (s *State) Validate() error {
	if s.Version != StateVersion {
		return crex.Newf(ErrInvalidState, "state version %d is not supported", s.Version)
	}

	if err := validateStateRecords(s.Instances, "instance", func(r *InstanceRecord) bool {
		return r.ID != "" && r.Image != "" && r.Provider != "" && r.Compute != ""
	}); err != nil {
		return err
	}
	return validateStateRecords(s.Volumes, "volume", func(r *VolumeRecord) bool {
		return r.ID != "" && r.Service != ""
	})
}

// Checks each record of one type with valid.
//
// A failure names recordType and the record's position, counting from 1.
func validateStateRecords[T any](records []T, recordType string, valid func(*T) bool) error {
	for i := range records {
		record := &records[i]
		if !valid(record) {
			return crex.At(crex.Newf(ErrInvalidState, "the %s record is missing a required field", recordType), recordType, i+1)
		}
	}
	return nil
}
