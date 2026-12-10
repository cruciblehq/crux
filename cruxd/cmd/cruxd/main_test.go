package main

import (
	"errors"
	"io/fs"
	"testing"

	"github.com/cruciblehq/crux/cruxd/server"
	"github.com/cruciblehq/crux/spec/trust"
	"github.com/cruciblehq/crux/utils/crex"
)

func checkBlame(t *testing.T, err error, want crex.Blame) {
	t.Helper()
	if got := crex.BlameOf(err); got != want {
		t.Errorf("BlameOf() = %q, want %q", got, want)
	}
}

func TestIdentityErrorMissingEnrollment(t *testing.T) {
	err := identityError(crex.Newf(server.ErrMissingEnrollment, "no enrollment path is set"))
	checkBlame(t, err, crex.BlameUser)
	if !errors.Is(err, server.ErrMissingEnrollment) {
		t.Errorf("identityError() = %v, want %v", err, server.ErrMissingEnrollment)
	}
}

func TestIdentityErrorInvalidEnrollment(t *testing.T) {
	checkBlame(t, identityError(trust.ErrInvalidEnrollment), crex.BlameSystem)
}

func TestIdentityErrorInvalidIdentity(t *testing.T) {
	checkBlame(t, identityError(server.ErrInvalidIdentity), crex.BlameSystem)
}

func TestIdentityErrorOther(t *testing.T) {
	err := identityError(fs.ErrPermission)
	checkBlame(t, err, crex.BlameUnknown)
	if !errors.Is(err, fs.ErrPermission) {
		t.Errorf("identityError() = %v, want %v", err, fs.ErrPermission)
	}
}
