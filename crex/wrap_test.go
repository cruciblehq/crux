package crex

import (
	"errors"
	"io"
	"testing"
)

func TestWrapNilReturnsNil(t *testing.T) {
	if err := Wrap(New("x"), nil); err != nil {
		t.Errorf("Wrap(nil) = %v, want nil", err)
	}
}

func TestWrapAddsIdentity(t *testing.T) {
	identity := New("failed to read")
	err := Wrap(identity, io.EOF)
	if !errors.Is(err, identity) || !errors.Is(err, io.EOF) {
		t.Errorf("error %v does not match its identity and its cause", err)
	}
	if got, want := err.Error(), "failed to read: EOF"; got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
}

func TestWrapfAddsReason(t *testing.T) {
	err := Wrapf(New("failed to read"), io.EOF, "file %q ends early", "x")
	if got, want := Reason(err), `file "x" ends early`; got != want {
		t.Errorf("Reason() = %q, want %q", got, want)
	}
}

func TestWrapOriginIsCaller(t *testing.T) {
	err := Wrap(New("x"), io.EOF)
	if got, want := originOf(asError(t, err).pcs).Function, testPackage+".TestWrapOriginIsCaller"; got != want {
		t.Errorf("origin = %q, want %q", got, want)
	}
}

func TestAtRecordsOrdinal(t *testing.T) {
	if got, want := Reason(At(Newf(New("x"), "bad"), "stage", 2)), "bad (at stage 2)"; got != want {
		t.Errorf("Reason() = %q, want %q", got, want)
	}
}

func TestAtNameRecordsName(t *testing.T) {
	if got, want := Reason(AtName(Newf(New("x"), "bad"), "service", "api")), `bad (at service "api")`; got != want {
		t.Errorf("Reason() = %q, want %q", got, want)
	}
}

func TestAtNilReturnsNil(t *testing.T) {
	if err := At(nil, "stage", 1); err != nil {
		t.Errorf("At(nil) = %v, want nil", err)
	}
}
