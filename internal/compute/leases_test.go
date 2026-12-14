package compute

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/cruciblehq/crux/spec/agent"
	"github.com/cruciblehq/crux/utils/httpx"
)

func TestCreateLease(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodPost, agent.PatternLeaseList), func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(httpx.HeaderLocation, agent.LeasePath("l1"))
		writeBody(t, w, http.StatusCreated, agent.MediaTypeLease, agent.Lease{ID: "l1"})
	})
	c := serveClient(t, mux)

	id, err := c.CreateLease(context.Background())
	if err != nil {
		t.Fatalf("CreateLease() = %v, want nil", err)
	}
	if id != "l1" {
		t.Errorf("CreateLease() = %q, want %q", id, "l1")
	}
}

func TestRemoveLease(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodDelete, agent.PatternLease), func(w http.ResponseWriter, r *http.Request) {
		if id := r.PathValue(agent.ParamLease); id != "l1" {
			t.Errorf("lease = %q, want %q", id, "l1")
		}
		w.WriteHeader(http.StatusNoContent)
	})
	c := serveClient(t, mux)

	if err := c.RemoveLease(context.Background(), "l1"); err != nil {
		t.Errorf("RemoveLease() = %v, want nil", err)
	}
}

func TestRemoveLeaseNotFound(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodDelete, agent.PatternLease), func(w http.ResponseWriter, r *http.Request) {
		writeError(t, w, agent.ErrorCodeLeaseNotFound, "lease not found")
	})
	c := serveClient(t, mux)

	if err := c.RemoveLease(context.Background(), "l1"); !errors.Is(err, agent.ErrLeaseNotFound) {
		t.Errorf("RemoveLease() = %v, want %v", err, agent.ErrLeaseNotFound)
	}
}
