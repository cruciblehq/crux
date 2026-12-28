package server

import (
	"context"
	"net/http"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/codec"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/xhttp"
)

// Creates a lease that lasts as long as this request.
//
// Answers 201 with the lease, one JSON object followed by a newline, and its
// path in the Location header, then keeps the response open. The lease ends
// when the client closes the request, or when [Server.EndAllLeases] is called.
func (s *Server) createLease(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	id, err := s.agent.CreateLease(ctx)
	if err != nil {
		fail(w, r, err)
		return
	}
	if err := writeLease(w, r, id); err != nil {
		return
	}
	select {
	case <-ctx.Done():
	case <-s.stopHolding:
	}
}

// Answers with lease id and flushes it, leaving the response open.
//
// An error means the client is gone, or the lease could not be encoded, in
// which case a failure is answered.
func writeLease(w http.ResponseWriter, r *http.Request, id agent.LeaseID) error {
	data, err := codec.Encode(agent.Lease{ID: id}, codec.JSON)
	if err != nil {
		fail(w, r, err)
		return err
	}
	w.Header().Set(xhttp.HeaderLocation, agent.LeasePath(id))
	w.Header().Set(xhttp.HeaderContentType, agent.MediaTypeLease.With(codec.JSON))
	w.WriteHeader(http.StatusCreated)
	if _, err := w.Write(append(data, '\n')); err != nil {
		return crex.From(crex.Explain(err)).
			Reason("lease %s could not be written to the response", id).
			Err()
	}
	if err := http.NewResponseController(w).Flush(); err != nil {
		return crex.From(crex.Explain(err)).
			Reason("lease %s could not be flushed to the client", id).
			Err()
	}
	return nil
}

// Removes the lease with its containers and images.
func (s *Server) removeLease(w http.ResponseWriter, r *http.Request) {
	if err := s.agent.RemoveLease(r.Context(), leaseID(r)); err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Returns the identity of the lease the request path names.
func leaseID(r *http.Request) agent.LeaseID {
	return agent.LeaseID(r.PathValue(agent.ParamLease))
}
