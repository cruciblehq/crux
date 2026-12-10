package compute

import (
	"context"
	"net/http"

	"github.com/cruciblehq/crux/spec/agent"
)

// Creates a lease.
func (c *client) CreateLease(ctx context.Context) (agent.LeaseID, error) {
	var l agent.Lease
	if err := c.call(ctx, http.MethodPost, agent.LeaseListPath(), subject{}, message{}, http.StatusCreated, message{
		agent.MediaTypeLease,
		&l,
	}); err != nil {
		return "", err
	}
	return l.ID, nil
}

// Removes the lease with its containers and images.
func (c *client) RemoveLease(ctx context.Context, id agent.LeaseID) error {
	return c.call(ctx, http.MethodDelete, agent.LeasePath(id), subject{lease: id}, message{}, http.StatusNoContent, message{})
}
