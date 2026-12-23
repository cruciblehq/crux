package server

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/codec"
	"github.com/cruciblehq/crux/xhttp"
)

func testLease(t *testing.T, ctx context.Context, s *Server) *http.Response {
	t.Helper()
	ts := httptest.NewServer(s)
	t.Cleanup(ts.Close)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ts.URL+agent.LeaseListPath(), nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func TestCreateLease(t *testing.T) {
	a := &fakeAgent{leases: make(chan context.Context, 1)}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	resp := testLease(t, ctx, newServer(t, a))
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusCreated)
	}
	if loc := resp.Header.Get(xhttp.HeaderLocation); loc != agent.LeasePath("l1") {
		t.Errorf("Location = %q, want %q", loc, agent.LeasePath("l1"))
	}
	line, err := bufio.NewReader(resp.Body).ReadBytes('\n')
	if err != nil {
		t.Fatal(err)
	}
	var l agent.Lease
	if err := codec.Decode(line, &l, codec.JSON); err != nil {
		t.Fatal(err)
	}
	if l.ID != "l1" {
		t.Errorf("ID = %q, want %q", l.ID, "l1")
	}

	leaseCtx := <-a.leases
	if leaseCtx.Err() != nil {
		t.Fatal("lease ended while its request is open")
	}
	cancel()
	<-leaseCtx.Done()
}

func TestEndAllLeases(t *testing.T) {
	a := &fakeAgent{leases: make(chan context.Context, 1)}
	s := newServer(t, a)
	resp := testLease(t, context.Background(), s)
	leaseCtx := <-a.leases

	s.EndAllLeases()
	<-leaseCtx.Done()
	if _, err := io.ReadAll(resp.Body); err != nil {
		t.Errorf("ReadAll() = %v, want the response to end cleanly", err)
	}
}

func TestRemoveLease(t *testing.T) {
	a := &fakeAgent{}

	w := serve(newServer(t, a), http.MethodDelete, agent.LeasePath("l1"), "", nil)
	if w.Code != http.StatusNoContent {
		t.Errorf("status = %d, want %d", w.Code, http.StatusNoContent)
	}
	if a.lease != "l1" {
		t.Errorf("lease = %q, want %q", a.lease, "l1")
	}
}

func TestRemoveLeaseNotFound(t *testing.T) {
	w := serve(newServer(t, &fakeAgent{err: agent.ErrLeaseNotFound}), http.MethodDelete, agent.LeasePath("l1"), "", nil)
	checkError(t, w, agent.ErrorCodeLeaseNotFound)
}
