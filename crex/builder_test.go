package crex

import (
	"errors"
	"strings"
	"testing"
)

const testPackage = "github.com/cruciblehq/crux/crex"

func asError(t *testing.T, err error) *Error {
	t.Helper()
	var e *Error
	if !errors.As(err, &e) {
		t.Fatalf("error %v holds no crex error", err)
	}
	return e
}

func TestFromNilReturnsNil(t *testing.T) {
	if err := From(nil).
		Description("failed to read").
		Err(); err != nil {
		t.Errorf("Err() = %v, want nil", err)
	}
}

func TestFailWithoutIdentity(t *testing.T) {
	err := Fail(nil).
		Description("failed to start").
		Err()
	if got, want := err.Error(), "failed to start"; got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
}

func TestIsAddsIdentities(t *testing.T) {
	a, b := New("a"), New("b")
	err := Fail(a).
		Is(b).
		Err()
	if !errors.Is(err, a) || !errors.Is(err, b) {
		t.Errorf("error %v does not match both identities", err)
	}
}

func TestErrOriginIsCaller(t *testing.T) {
	err := Fail(nil).
		Description("x").
		Err()
	if got, want := originOf(asError(t, err).pcs).Function, testPackage+".TestErrOriginIsCaller"; got != want {
		t.Errorf("origin = %q, want %q", got, want)
	}
}

func TestStackOnlyWhereChainStarts(t *testing.T) {
	inner := Fail(nil).
		Description("x").
		Err()
	outer := From(inner).
		Description("y").
		Err()
	if n := len(asError(t, inner).pcs); n < 2 {
		t.Errorf("calls kept where the chain starts = %d, want the stack", n)
	}
	if n := len(asError(t, outer).pcs); n != 1 {
		t.Errorf("calls kept above the start = %d, want 1", n)
	}
}

func TestBlameBelowIsKept(t *testing.T) {
	err := From(Developerf(New("x"), "x")).
		Blame(BlameUser).
		Err()
	if got := BlameOf(err); got != BlameDeveloper {
		t.Errorf("BlameOf() = %q, want %q", got, BlameDeveloper)
	}
	details := asError(t, err).details
	if len(details) != 1 || details[0].key != ignoredBlameKey || details[0].text() != BlameUser.String() {
		t.Errorf("details = %v, want the ignored blame", details)
	}
}

func TestBlameConflictFailsAssertion(t *testing.T) {
	turnOnAssertions(t)
	r := panicOf(func() {
		_ = From(Developerf(New("x"), "x")).
			Blame(BlameUser).
			Err()
	})
	if msg, _ := r.(string); !strings.Contains(msg, "blame user") {
		t.Errorf("panic = %v, want an assertion that names the blame given", r)
	}
}

func TestSameBlameIsKept(t *testing.T) {
	err := From(Developerf(New("x"), "x")).
		Blame(BlameDeveloper).
		Err()
	if got := BlameOf(err); got != BlameDeveloper {
		t.Errorf("BlameOf() = %q, want %q", got, BlameDeveloper)
	}
	if details := asError(t, err).details; len(details) != 0 {
		t.Errorf("details = %v, want none", details)
	}
}

func TestBlameUnknownKeepsBlameBelow(t *testing.T) {
	err := From(Userf(New("x"), "x")).
		Blame(BlameUnknown).
		Err()
	if got := BlameOf(err); got != BlameUser {
		t.Errorf("BlameOf() = %q, want %q", got, BlameUser)
	}
	if details := asError(t, err).details; len(details) != 0 {
		t.Errorf("details = %v, want none", details)
	}
}

func TestSecondaryIsNotMatched(t *testing.T) {
	cleanup := New("cleanup failed")
	err := Fail(New("x")).
		Secondary(cleanup).
		Err()
	if errors.Is(err, cleanup) {
		t.Error("errors.Is() matched the secondary error, want no match")
	}
}

func TestSecondaryNilAddsNothing(t *testing.T) {
	err := Fail(New("x")).
		Secondary(nil).
		Err()
	if n := len(asError(t, err).secondary); n != 0 {
		t.Errorf("secondary errors = %d, want 0", n)
	}
}
