package agent

import "github.com/cruciblehq/spec/manifest"

// State of a blueprint on the instance.
type BlueprintStatus struct {
	Blueprint manifest.BlueprintID `codec:"blueprint"` // Blueprint the state is of.
	Replicas  []ReplicaStatus      `codec:"replicas"`  // State of each replica, ordered by slice ID.
}
