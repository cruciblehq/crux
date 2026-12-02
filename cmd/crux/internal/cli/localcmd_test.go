package cli

import (
	"errors"
	"testing"

	"github.com/cruciblehq/crux/compute"
	"github.com/cruciblehq/utils-go/crex"
)

func localErrorReason(t *testing.T, err error) string {
	t.Helper()
	var cerr *crex.Error
	if !errors.As(err, &cerr) {
		t.Fatalf("error %v is not a crex error", err)
	}
	return cerr.Reason()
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
	var cerr *crex.Error
	if !errors.As(err, &cerr) {
		t.Fatalf("error %v is not a crex error", err)
	}
	if got, want := cerr.Reason(), "the local instance is not started"; got != want {
		t.Errorf("reason = %q, want %q", got, want)
	}
	if got, want := cerr.Recovery(), "Start it."; got != want {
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
	other := compute.ErrCruxd
	if got := localError(other, "cannot start local instance", ""); got != other {
		t.Errorf("localError(other) = %v, want %v", got, other)
	}
}
