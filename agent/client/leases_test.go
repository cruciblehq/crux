package client

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/codec"
	"github.com/cruciblehq/crux/xhttp"
)

func serveLease(t *testing.T, mux *http.ServeMux) <-chan struct{} {
	t.Helper()
	ended := make(chan struct{})
	mux.HandleFunc(route(http.MethodPost, agent.PatternLeaseList), func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(xhttp.HeaderLocation, agent.LeasePath("l1"))
		w.Header().Set(xhttp.HeaderContentType, agent.MediaTypeLease.With(codec.JSON))
		w.WriteHeader(http.StatusCreated)
		w.Write([]byte("{\"id\":\"l1\"}\n"))
		http.NewResponseController(w).Flush()
		<-r.Context().Done()
		close(ended)
	})
	return ended
}

func TestCreateLease(t *testing.T) {
	mux := http.NewServeMux()
	ended := serveLease(t, mux)
	c := serveClient(t, mux)

	id, err := c.CreateLease(context.Background())
	if err != nil {
		t.Fatalf("CreateLease() = %v, want nil", err)
	}
	if id != "l1" {
		t.Errorf("CreateLease() = %q, want %q", id, "l1")
	}
	c.Close()
	<-ended
}

func TestCreateLeaseEndsWithContext(t *testing.T) {
	mux := http.NewServeMux()
	ended := serveLease(t, mux)
	c := serveClient(t, mux)
	ctx, cancel := context.WithCancel(context.Background())

	if _, err := c.CreateLease(ctx); err != nil {
		t.Fatalf("CreateLease() = %v, want nil", err)
	}
	cancel()
	<-ended
}

func TestRemoveLeaseEndsRequest(t *testing.T) {
	mux := http.NewServeMux()
	ended := serveLease(t, mux)
	mux.HandleFunc(route(http.MethodDelete, agent.PatternLease), func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	c := serveClient(t, mux)
	id, err := c.CreateLease(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if err := c.RemoveLease(context.Background(), id); err != nil {
		t.Errorf("RemoveLease() = %v, want nil", err)
	}
	<-ended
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
