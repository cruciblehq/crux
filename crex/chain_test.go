package crex

import (
	"errors"
	"testing"
)

func TestDescriptionIsOutermost(t *testing.T) {
	inner := Newf(New("invalid version"), "version %q is not valid", "1.x")
	outer := From(inner).
		Description("failed to pull resource").
		Err()
	if got, want := Description(outer), "failed to pull resource"; got != want {
		t.Errorf("Description() = %q, want %q", got, want)
	}
}

func TestDescriptionFallsBackToIdentity(t *testing.T) {
	err := Newf(New("invalid version"), "version %q is not valid", "1.x")
	if got, want := Description(err), "invalid version"; got != want {
		t.Errorf("Description() = %q, want %q", got, want)
	}
}

func TestDescriptionOfForeignError(t *testing.T) {
	if got := Description(errors.New("boom")); got != "" {
		t.Errorf("Description() = %q, want empty", got)
	}
}

func TestReasonIsDeepest(t *testing.T) {
	inner := Newf(New("x"), "the inner reason")
	outer := From(inner).
		Reason("the outer reason").
		Err()
	if got, want := Reason(outer), "the inner reason"; got != want {
		t.Errorf("Reason() = %q, want %q", got, want)
	}
}

func TestReasonIncludesPositions(t *testing.T) {
	err := At(At(Newf(New("x"), "the step is empty"), "step", 1), "stage", 2)
	if got, want := Reason(err), "the step is empty (at stage 2 > step 1)"; got != want {
		t.Errorf("Reason() = %q, want %q", got, want)
	}
}

func TestReasonFallsBackToCause(t *testing.T) {
	err := From(errors.New("boom")).
		Description("failed to read").
		Err()
	if got, want := Reason(err), "boom"; got != want {
		t.Errorf("Reason() = %q, want %q", got, want)
	}
}

func TestReasonOfForeignError(t *testing.T) {
	if got, want := Reason(errors.New("boom")), "boom"; got != want {
		t.Errorf("Reason() = %q, want %q", got, want)
	}
}

func TestReasonOfNil(t *testing.T) {
	if got := Reason(nil); got != "" {
		t.Errorf("Reason(nil) = %q, want empty", got)
	}
}

func TestRecoveryIsOutermost(t *testing.T) {
	inner := Fail(New("x")).
		Recovery("Use a new version.").
		Err()
	outer := From(inner).
		Recovery("Raise resource.version in crucible.yaml.").
		Err()
	if got, want := Recovery(outer), "Raise resource.version in crucible.yaml."; got != want {
		t.Errorf("Recovery() = %q, want %q", got, want)
	}
}

func TestBlameOfIsSetBlame(t *testing.T) {
	err := From(Userf(New("x"), "x")).
		Description("y").
		Err()
	if got := BlameOf(err); got != BlameUser {
		t.Errorf("BlameOf() = %q, want %q", got, BlameUser)
	}
}

func TestBlameOfWithoutBlame(t *testing.T) {
	if got := BlameOf(Newf(New("x"), "x")); got != BlameUnknown {
		t.Errorf("BlameOf() = %q, want %q", got, BlameUnknown)
	}
}

func TestIsTransient(t *testing.T) {
	inner := Fail(New("x")).
		Transient().
		Err()
	err := From(inner).
		Description("y").
		Err()
	if !IsTransient(err) {
		t.Error("IsTransient() = false, want true")
	}
	if IsTransient(Newf(New("x"), "x")) {
		t.Error("IsTransient() = true for an error not marked, want false")
	}
}

func TestPublicReasonCoversErrorBelow(t *testing.T) {
	check := At(Newf(New("invalid version"), "version %q is not valid", "1.x"), "release", 1)
	answer := From(check).
		Public().
		Err()
	outside := From(answer).
		Reason("the handler gave up").
		Err()
	got, ok := PublicReason(outside)
	if !ok || got != `version "1.x" is not valid (at release 1)` {
		t.Errorf("PublicReason() = %q, %t, want the check's reason", got, ok)
	}
}

func TestPublicReasonWithoutPublicError(t *testing.T) {
	if got, ok := PublicReason(Newf(New("x"), "the disk is full")); ok {
		t.Errorf("PublicReason() = %q, true, want none", got)
	}
}

func TestChainLooksThroughJoin(t *testing.T) {
	err := errors.Join(Newf(New("x"), "the inner reason"))
	if got, want := Reason(err), "the inner reason"; got != want {
		t.Errorf("Reason() = %q, want %q", got, want)
	}
}

func TestDetailOfIsOutermost(t *testing.T) {
	inner := Fail(New("x")).
		Detail("request_id", Safe("inner")).
		Err()
	outer := From(inner).
		Detail("request_id", "outer").
		Err()
	got, ok := DetailOf(outer, "request_id")
	if !ok || got != "outer" {
		t.Errorf("DetailOf() = %v, %t, want %q, true", got, ok, "outer")
	}
}

func TestDetailOfRemovesSafeMark(t *testing.T) {
	err := Fail(New("x")).
		Detail("attempts", Safe(3)).
		Err()
	got, ok := DetailOf(err, "attempts")
	if !ok || got != 3 {
		t.Errorf("DetailOf() = %v, %t, want 3, true", got, ok)
	}
}

func TestDetailOfMissing(t *testing.T) {
	if got, ok := DetailOf(Newf(New("x"), "x"), "request_id"); ok {
		t.Errorf("DetailOf() = %v, true, want none", got)
	}
}
