package client

import (
	"context"
	"net/http"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/manifest/bundle"
)

// Creates the blueprint id on the instance from info, without starting it.
func (c *Client) CreateBlueprint(ctx context.Context, id bundle.BlueprintID, info agent.BlueprintInfo) error {
	if err := id.Validate(); err != nil {
		return err
	}
	return c.call(ctx, http.MethodPut, agent.BlueprintPath(id), subject{blueprint: id}, message{
		agent.MediaTypeBlueprintInfo,
		info,
	}, http.StatusCreated, message{})
}

// Starts the blueprint.
func (c *Client) StartBlueprint(ctx context.Context, id bundle.BlueprintID) error {
	if err := id.Validate(); err != nil {
		return err
	}
	return c.call(ctx, http.MethodPost, agent.BlueprintStartPath(id), subject{blueprint: id}, message{}, http.StatusNoContent, message{})
}

// Stops the blueprint's workers.
func (c *Client) StopBlueprint(ctx context.Context, id bundle.BlueprintID) error {
	if err := id.Validate(); err != nil {
		return err
	}
	return c.call(ctx, http.MethodPost, agent.BlueprintStopPath(id), subject{blueprint: id}, message{}, http.StatusNoContent, message{})
}

// Returns the blueprint's state.
func (c *Client) ReadBlueprint(ctx context.Context, id bundle.BlueprintID) (agent.Blueprint, error) {
	if err := id.Validate(); err != nil {
		return agent.Blueprint{}, err
	}
	var b agent.Blueprint
	if err := c.call(ctx, http.MethodGet, agent.BlueprintPath(id), subject{blueprint: id}, message{}, http.StatusOK, message{
		agent.MediaTypeBlueprint,
		&b,
	}); err != nil {
		return agent.Blueprint{}, err
	}
	return b, nil
}

// Returns the blueprints on the instance, ordered by name and version.
func (c *Client) ListBlueprints(ctx context.Context) ([]bundle.BlueprintID, error) {
	var list agent.BlueprintList
	if err := c.call(ctx, http.MethodGet, agent.BlueprintListPath(), subject{}, message{}, http.StatusOK, message{
		agent.MediaTypeBlueprintList,
		&list,
	}); err != nil {
		return nil, err
	}
	return list.Blueprints, nil
}

// Removes the slices, images, and record of the blueprint.
func (c *Client) RemoveBlueprint(ctx context.Context, id bundle.BlueprintID) error {
	if err := id.Validate(); err != nil {
		return err
	}
	return c.call(ctx, http.MethodDelete, agent.BlueprintPath(id), subject{blueprint: id}, message{}, http.StatusNoContent, message{})
}
