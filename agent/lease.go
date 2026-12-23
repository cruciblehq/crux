package agent

import "github.com/cruciblehq/crux/crex"

// Identifies a lease.
//
// The agent names each lease when it creates it, and the client names it on
// every later operation on that lease. The identity is opaque to the client.
type LeaseID string

// A lease on the instance.
//
// Groups the images and containers of one piece of work, so they are removed
// together when the work is done. Returned when the agent creates a lease.
type Lease struct {
	ID LeaseID `codec:"id"` // The lease's identity.
}

// Checks the lease.
//
// Fails with [ErrInvalidLease] when ID is empty.
func (l Lease) Validate() error {
	if l.ID == "" {
		return crex.Newf(ErrInvalidLease, "the lease has no ID")
	}
	return nil
}
