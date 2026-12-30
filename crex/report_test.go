package crex

import (
	"fmt"
	"io/fs"
	"slices"
	"syscall"
	"testing"
)

func TestReportOfNil(t *testing.T) {
	r := ReportOf(nil)
	if r.Fingerprint != "" || r.Errors != nil {
		t.Errorf("ReportOf(nil) = %+v, want an empty report", r)
	}
}

func TestReportLeavesOutPrivateValues(t *testing.T) {
	inner := Newf(New("invalid version"), "version %q of %s is not valid", "1.x", Safe("crux"))
	err := From(inner).
		Description("failed to pull %s", "acme/api").
		Detail("path", "/home/someone").
		Detail("attempts", Safe(3)).
		AtName("service", "api").
		Err()
	r := ReportOf(err)
	outer, deepest := r.Errors[0], r.Errors[1]
	if got, want := outer.Description, "failed to pull <redacted>"; got != want {
		t.Errorf("description = %q, want %q", got, want)
	}
	if got, want := deepest.Reason, "version <redacted> of crux is not valid"; got != want {
		t.Errorf("reason = %q, want %q", got, want)
	}
	if got, want := outer.Details["path"], redactedMarker; got != want {
		t.Errorf("detail path = %q, want %q", got, want)
	}
	if got, want := outer.Details["attempts"], "3"; got != want {
		t.Errorf("detail attempts = %q, want %q", got, want)
	}
	if got, want := outer.Position, "service <redacted>"; got != want {
		t.Errorf("position = %q, want %q", got, want)
	}
}

func TestReportKeepsIdentitiesAndBlame(t *testing.T) {
	r := ReportOf(Developerf(New("missing client"), "no client was given"))
	if r.Blame != BlameDeveloper {
		t.Errorf("blame = %q, want %q", r.Blame, BlameDeveloper)
	}
	if got, want := r.Errors[0].Identities, []string{"missing client"}; !slices.Equal(got, want) {
		t.Errorf("identities = %q, want %q", got, want)
	}
}

func TestReportHasStack(t *testing.T) {
	r := ReportOf(Newf(New("x"), "x"))
	if len(r.Stack) == 0 || r.Stack[0].Function != testPackage+".TestReportHasStack" {
		t.Errorf("stack = %+v, want it to start at the test", r.Stack)
	}
}

func failWith(value string) error {
	return Newf(New("invalid value"), "value %q is not valid", value)
}

func TestReportFingerprintIgnoresValues(t *testing.T) {
	if a, b := ReportOf(failWith("a")).Fingerprint, ReportOf(failWith("b")).Fingerprint; a != b {
		t.Errorf("fingerprints = %q and %q, want them equal", a, b)
	}
}

func TestReportFingerprintTellsFailuresApart(t *testing.T) {
	a := ReportOf(failWith("a")).Fingerprint
	b := ReportOf(Newf(New("other"), "x")).Fingerprint
	if a == b {
		t.Errorf("fingerprints = %q for two failures, want them different", a)
	}
}

func TestReportCauseType(t *testing.T) {
	cause := &fs.PathError{
		Op:   "write",
		Path: "/home/someone",
		Err:  syscall.ENOSPC,
	}
	r := ReportOf(From(cause).
		Description("failed to write").
		Err())
	if got, want := r.Cause, fmt.Sprintf("*fs.PathError (%s)", syscall.ENOSPC.Error()); got != want {
		t.Errorf("cause = %q, want %q", got, want)
	}
}

func TestReportSecondary(t *testing.T) {
	r := ReportOf(Fail(New("x")).
		Secondary(Newf(New("cleanup failed"), "y")).
		Err())
	if len(r.Secondary) != 1 || r.Secondary[0].Errors[0].Identities[0] != "cleanup failed" {
		t.Errorf("secondary = %+v, want the cleanup failure", r.Secondary)
	}
}

func TestReportContextIsWritable(t *testing.T) {
	r := ReportOf(Newf(New("x"), "x"))
	r.Context["version"] = "1.0.0"
	if got := r.Context["version"]; got != "1.0.0" {
		t.Errorf("context version = %q, want %q", got, "1.0.0")
	}
}
