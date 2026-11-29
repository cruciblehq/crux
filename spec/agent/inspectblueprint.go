package agent

import "github.com/cruciblehq/spec/manifest"

// Requests the state of a blueprint on the instance.
type InspectBlueprintRequest struct {
	Blueprint manifest.BlueprintID `codec:"blueprint"` // Target blueprint.
}

// Carries the state of a blueprint on the instance.
type InspectBlueprintResponse struct {
	Status BlueprintStatus `codec:"status"` // State of the blueprint.
}
