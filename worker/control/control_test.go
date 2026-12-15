//go:build linux

package control

import (
	"errors"
	"io"
	"testing"

	"github.com/cruciblehq/crux/crex"
)

func TestControlSendEmpty(t *testing.T) {
	a, _ := testControlPair(t)
	if err := a.send(nil); !errors.Is(err, ErrInvalidMessage) {
		t.Errorf("send() = %v, want %v", err, ErrInvalidMessage)
	}
}

func TestReceiveAssignment(t *testing.T) {
	a, b := testControlPair(t)
	if err := a.SendAssignment(validAssignment()); err != nil {
		t.Fatal(err)
	}
	got, err := b.ReceiveAssignment()
	if err != nil {
		t.Fatal(err)
	}
	if got != validAssignment() {
		t.Errorf("ReceiveAssignment() = %+v, want %+v", got, validAssignment())
	}
}

func TestReceiveAssignment_Closed(t *testing.T) {
	a, b := testControlPair(t)
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := b.ReceiveAssignment(); !errors.Is(err, io.EOF) {
		t.Errorf("ReceiveAssignment() = %v, want %v", err, io.EOF)
	}
}

func TestReceiveAssignment_NotAnAssignment(t *testing.T) {
	a, b := testControlPair(t)
	if err := a.send([]byte("not an assignment")); err != nil {
		t.Fatal(err)
	}
	if _, err := b.ReceiveAssignment(); !errors.Is(err, ErrInvalidAssignment) {
		t.Errorf("ReceiveAssignment() = %v, want %v", err, ErrInvalidAssignment)
	}
}

func TestReceiveAssignment_Invalid(t *testing.T) {
	a, b := testControlPair(t)
	invalid := validAssignment()
	invalid.Cgroup = "crux/worker"
	if err := a.SendAssignment(invalid); err != nil {
		t.Fatal(err)
	}
	if _, err := b.ReceiveAssignment(); !errors.Is(err, ErrInvalidAssignment) {
		t.Errorf("ReceiveAssignment() = %v, want %v", err, ErrInvalidAssignment)
	}
}

func TestAwaitClose(t *testing.T) {
	a, b := testControlPair(t)
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	if err := b.AwaitClose(); err != nil {
		t.Errorf("AwaitClose() = %v, want nil", err)
	}
}

func TestAwaitClose_Message(t *testing.T) {
	a, b := testControlPair(t)
	if err := a.send([]byte("more")); err != nil {
		t.Fatal(err)
	}
	err := b.AwaitClose()
	if !errors.Is(err, ErrInvalidMessage) {
		t.Errorf("AwaitClose() = %v, want %v", err, ErrInvalidMessage)
	}
	if got := crex.BlameOf(err); got != crex.BlameDeveloper {
		t.Errorf("blame = %q, want %q", got, crex.BlameDeveloper)
	}
}
