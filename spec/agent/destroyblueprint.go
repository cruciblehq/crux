package agent

import "github.com/cruciblehq/spec/manifest"

// Requests the destruction of everything a blueprint has on the instance.
type DestroyBlueprintRequest struct {
	Blueprint manifest.BlueprintID `codec:"blueprint"` // Target blueprint.
}

// Confirms the destruction of a blueprint on the instance.
type DestroyBlueprintResponse struct {
}
