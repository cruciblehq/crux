package crex

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strconv"
	"strings"
	"testing"
)

func TestErrorRendersDescriptionAndReason(t *testing.T) {
	err := Newf(New("invalid version"), "version %q is not valid", "1.x")
	if got, want := err.Error(), `invalid version: version "1.x" is not valid`; got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
}

func TestErrorWithoutDescription(t *testing.T) {
	err := At(From(errors.New("boom")).Err(), "stage", 1)
	if got, want := err.Error(), "boom (at stage 1)"; got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
}

func TestErrorWithNothing(t *testing.T) {
	if got, want := Fail(nil).Err().Error(), unnamedFailure; got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
}

func TestUnwrapMatchesIdentitiesAndCause(t *testing.T) {
	identity := New("failed to read")
	err := Wrap(identity, io.EOF)
	if !errors.Is(err, identity) || !errors.Is(err, io.EOF) {
		t.Errorf("error %v does not match its identity and its cause", err)
	}
}

func TestFormatQuoted(t *testing.T) {
	err := Newf(New("x"), "y")
	if got, want := fmt.Sprintf("%q", err), strconv.Quote(err.Error()); got != want {
		t.Errorf("Sprintf(%%q) = %s, want %s", got, want)
	}
}

func TestFormatChain(t *testing.T) {
	inner := Userf(New("invalid version"), "version %q is not valid", "1.x")
	outer := From(inner).
		Description("failed to pull resource").
		Err()
	lines := strings.Split(fmt.Sprintf("%+v", outer), "\n")
	if len(lines) != 2 {
		t.Fatalf("lines = %q, want one for each error", lines)
	}
	if !strings.HasPrefix(lines[1], `invalid version: version "1.x" is not valid (`+testPackage+".TestFormatChain") {
		t.Errorf("line = %q, want the inner error with its origin", lines[1])
	}
}

func logValueMap(t *testing.T, err error) map[string]slog.Value {
	t.Helper()
	attrs, ok := asCrexError(asError(t, err).LogValue())
	if !ok {
		t.Fatal("LogValue() is not a crex error group")
	}
	return attrs
}

func TestLogValueHoldsChain(t *testing.T) {
	err := From(io.ErrShortWrite).
		Description("failed to save").
		Reason("the disk is full").
		Recovery("Free some space.").
		Blame(BlameSystem).
		Transient().
		Detail("path", "/x").
		Err()
	attrs := logValueMap(t, err)
	for key, want := range map[string]string{
		attrBlame:       "system",
		attrDescription: "failed to save",
		attrReason:      "the disk is full",
		attrRecovery:    "Free some space.",
		attrCause:       "short write",
	} {
		if got := attrs[key].String(); got != want {
			t.Errorf("attribute %s = %q, want %q", key, got, want)
		}
	}
	if !attrs[attrTransient].Bool() {
		t.Error("attribute transient = false, want true")
	}
	if got := attrs[attrDetails].String(); !strings.Contains(got, "path=/x") {
		t.Errorf("attribute details = %q, want the path", got)
	}
	if got := attrs[attrOrigin].String(); !strings.Contains(got, "TestLogValueHoldsChain (error_test.go:") {
		t.Errorf("attribute origin = %q, want the test and its file", got)
	}
}

func TestLogValueLeavesOutCauseItStandsFor(t *testing.T) {
	attrs := logValueMap(t, From(errors.New("boom")).
		Description("failed to read").
		Err())
	if _, ok := attrs[attrCause]; ok {
		t.Error("attribute cause is set, want it left out since the reason is its text")
	}
}
