package crex

import (
	"errors"
	"testing"
)

func TestNewfHasNoBlame(t *testing.T) {
	identity := New("invalid version")
	err := Newf(identity, "version %q is not valid", "1.x")
	if !errors.Is(err, identity) {
		t.Errorf("error %v does not match its identity", err)
	}
	if got := BlameOf(err); got != BlameUnknown {
		t.Errorf("BlameOf() = %q, want %q", got, BlameUnknown)
	}
	if got, want := Reason(err), `version "1.x" is not valid`; got != want {
		t.Errorf("Reason() = %q, want %q", got, want)
	}
}

func TestUserf(t *testing.T) {
	if got := BlameOf(Userf(New("x"), "x")); got != BlameUser {
		t.Errorf("BlameOf() = %q, want %q", got, BlameUser)
	}
}

func TestSystemf(t *testing.T) {
	if got := BlameOf(Systemf(New("x"), "x")); got != BlameSystem {
		t.Errorf("BlameOf() = %q, want %q", got, BlameSystem)
	}
}

func TestDeveloperf(t *testing.T) {
	if got := BlameOf(Developerf(New("x"), "x")); got != BlameDeveloper {
		t.Errorf("BlameOf() = %q, want %q", got, BlameDeveloper)
	}
}

func TestNewfOriginIsCaller(t *testing.T) {
	err := Newf(New("x"), "x")
	if got, want := originOf(asError(t, err).pcs).Function, testPackage+".TestNewfOriginIsCaller"; got != want {
		t.Errorf("origin = %q, want %q", got, want)
	}
}
