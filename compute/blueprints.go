package compute

import (
	"context"
	"net/http"

	"github.com/cruciblehq/spec/agent"
	"github.com/cruciblehq/spec/manifest"
)

// Creates the blueprint id on the instance from info, without starting it.
func (c *client) CreateBlueprint(ctx context.Context, id manifest.BlueprintID, info agent.BlueprintInfo) error {
	return c.call(ctx, http.MethodPut, agent.BlueprintPath(id), agent.MediaTypeBlueprintInfo, info, http.StatusCreated, "", nil)
}

// Starts the blueprint.
func (c *client) StartBlueprint(ctx context.Context, id manifest.BlueprintID) error {
	return c.call(ctx, http.MethodPost, agent.BlueprintStartPath(id), "", nil, http.StatusNoContent, "", nil)
}

// Stops the workers of the blueprint.
func (c *client) StopBlueprint(ctx context.Context, id manifest.BlueprintID) error {
	return c.call(ctx, http.MethodPost, agent.BlueprintStopPath(id), "", nil, http.StatusNoContent, "", nil)
}

// Returns the state of the blueprint.
func (c *client) ReadBlueprint(ctx context.Context, id manifest.BlueprintID) (agent.Blueprint, error) {
	var b agent.Blueprint
	if err := c.call(ctx, http.MethodGet, agent.BlueprintPath(id), "", nil, http.StatusOK, agent.MediaTypeBlueprint, &b); err != nil {
		return agent.Blueprint{}, err
	}
	return b, nil
}

// Returns the blueprints on the instance, ordered by name and version.
func (c *client) ListBlueprints(ctx context.Context) ([]manifest.BlueprintID, error) {
	var list agent.BlueprintList
	if err := c.call(ctx, http.MethodGet, agent.BlueprintListPath(), "", nil, http.StatusOK, agent.MediaTypeBlueprintList, &list); err != nil {
		return nil, err
	}
	return list.Blueprints, nil
}

// Removes the slices, images, and record of the blueprint.
func (c *client) RemoveBlueprint(ctx context.Context, id manifest.BlueprintID) error {
	return c.call(ctx, http.MethodDelete, agent.BlueprintPath(id), "", nil, http.StatusNoContent, "", nil)
}
