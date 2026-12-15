package main

import (
	"errors"
	"testing"

	"github.com/cruciblehq/crux/agent/client"
	"github.com/cruciblehq/crux/compute"
	"github.com/cruciblehq/crux/crex"
)

func localErrorReason(t *testing.T, err error) string {
	t.Helper()
	if got := crex.BlameOf(err); got != crex.BlameUser {
		t.Errorf("BlameOf() = %q, want %q", got, crex.BlameUser)
	}
	return crex.Reason(err)
}

func TestLocalErrorNotFound(t *testing.T) {
	err := localError(compute.ErrInstanceNotFound, "cannot remove local instance", "")
	if got, want := localErrorReason(t, err), "there is no local instance"; got != want {
		t.Errorf("reason = %q, want %q", got, want)
	}
	if !errors.Is(err, compute.ErrInstanceNotFound) {
		t.Errorf("errors.Is(err, ErrInstanceNotFound) = false, want true")
	}
}

func TestLocalErrorNotStarted(t *testing.T) {
	err := localError(compute.ErrInstanceNotStarted, "cannot stop local instance", "Start it.")
	if got, want := localErrorReason(t, err), "the local instance is not started"; got != want {
		t.Errorf("reason = %q, want %q", got, want)
	}
	if got, want := crex.Recovery(err), "Start it."; got != want {
		t.Errorf("recovery = %q, want %q", got, want)
	}
}

func TestLocalErrorStarted(t *testing.T) {
	err := localError(compute.ErrInstanceStarted, "cannot start local instance", "")
	if got, want := localErrorReason(t, err), "the local instance is already started"; got != want {
		t.Errorf("reason = %q, want %q", got, want)
	}
}

func TestLocalErrorExists(t *testing.T) {
	err := localError(compute.ErrInstanceExists, "cannot start local instance", "")
	if got, want := localErrorReason(t, err), "the local instance already exists"; got != want {
		t.Errorf("reason = %q, want %q", got, want)
	}
}

func TestLocalErrorOther(t *testing.T) {
	err := localError(crex.Systemf(client.ErrCruxd, "cruxd is down"), "cannot start local instance", "")
	if got := crex.BlameOf(err); got != crex.BlameSystem {
		t.Errorf("BlameOf() = %q, want %q, the blame set below", got, crex.BlameSystem)
	}
	if got, want := crex.Description(err), "cannot start local instance"; got != want {
		t.Errorf("Description() = %q, want %q", got, want)
	}
	if !errors.Is(err, client.ErrCruxd) {
		t.Errorf("errors.Is(err, ErrCruxd) = false, want true")
	}
}
