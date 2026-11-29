package agent

import "github.com/cruciblehq/spec/manifest"

// Requests the blueprints on the instance.
type ListBlueprintsRequest struct {
}

// Carries the blueprints on the instance.
type ListBlueprintsResponse struct {
	Blueprints []manifest.BlueprintID `codec:"blueprints"` // Blueprints the instance runs, ordered by name and version.
}
