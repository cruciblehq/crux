package client

import (
	"bufio"
	"context"
	"net/http"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/codec"
	"github.com/cruciblehq/crux/crex"
)

// Creates a lease that lasts until [Client.DeleteLease] deletes it or ctx ends.
//
// The request that creates the lease stays open while the lease lasts, and
// the agent deletes the lease when that request ends. So the lease also ends
// when the client is closed, or when the connection to the agent is lost.
func (c *Client) CreateLease(ctx context.Context) (agent.LeaseID, error) {
	resp, err := c.send(ctx, http.MethodPost, agent.LeaseListPath(), message{})
	if err != nil {
		return "", err
	}
	var l agent.Lease
	if err := readLease(resp, &l); err != nil {
		resp.Body.Close()
		return "", err
	}
	stop := context.AfterFunc(ctx, func() {
		c.endLease(l.ID)
	})
	c.mu.Lock()
	c.leases[l.ID] = func() {
		stop()
		resp.Body.Close()
	}
	c.mu.Unlock()
	return l.ID, nil
}

// Deletes the lease with its containers and images, and ends the request that
// holds it.
func (c *Client) DeleteLease(ctx context.Context, id agent.LeaseID) error {
	err := c.call(ctx, http.MethodDelete, agent.LeasePath(id), subject{lease: id}, message{}, http.StatusNoContent, message{})
	c.endLease(id)
	return err
}

// Ends the request that holds lease id, if it is still open, so the agent
// deletes the lease.
func (c *Client) endLease(id agent.LeaseID) {
	c.mu.Lock()
	end, ok := c.leases[id]
	delete(c.leases, id)
	c.mu.Unlock()
	if ok {
		end()
	}
}

// Ends the requests that hold the client's leases.
func (c *Client) endAllLeases() {
	c.mu.Lock()
	ends := c.leases
	c.leases = make(map[agent.LeaseID]func())
	c.mu.Unlock()
	for _, end := range ends {
		end()
	}
}

// Reads the lease from resp, the response that creates it, which stays open
// after the lease.
//
// The lease is the first line of the body, in JSON. A line longer than the
// buffer of a [bufio.Reader] is not a lease.
func readLease(resp *http.Response, l *agent.Lease) error {
	if err := checkResponse(resp, subject{}, http.StatusCreated, agent.MediaTypeLease.With(codec.JSON)); err != nil {
		return err
	}
	line, err := bufio.NewReader(resp.Body).ReadSlice('\n')
	if err != nil {
		return crex.From(crex.Explain(err)).
			Is(ErrAgent).
			Description("failed to read the agent's answer").
			Err()
	}
	if err := codec.Decode(line, l, codec.JSON); err != nil {
		return crex.From(err).
			Is(ErrAgent).
			Reason("the agent's answer does not decode").
			Blame(crex.BlameSystem).
			Err()
	}
	return nil
}
