//go:build linux

package control

import (
	"bytes"
	"errors"
	"io"
	"os"
	"testing"

	"golang.org/x/sys/unix"
)

func testControlPair(t *testing.T) (*Control, *Control) {
	t.Helper()
	a, b, err := ControlPair()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = a.Close()
		_ = b.Close()
	})
	return a, b
}

func receive(t *testing.T, c *Control) []byte {
	t.Helper()
	msg, err := c.receive()
	if err != nil {
		t.Fatal(err)
	}
	return msg
}

func TestControlSendReceive(t *testing.T) {
	a, b := testControlPair(t)
	if err := a.send([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	if got := receive(t, b); string(got) != "hello" {
		t.Errorf("receive() = %q, want %q", got, "hello")
	}
}

func TestControlKeepsBoundaries(t *testing.T) {
	a, b := testControlPair(t)
	if err := a.send([]byte("one")); err != nil {
		t.Fatal(err)
	}
	if err := a.send([]byte("two")); err != nil {
		t.Fatal(err)
	}
	if got := receive(t, b); string(got) != "one" {
		t.Errorf("first receive() = %q, want %q", got, "one")
	}
	if got := receive(t, b); string(got) != "two" {
		t.Errorf("second receive() = %q, want %q", got, "two")
	}
}

func TestControlLargeMessage(t *testing.T) {
	a, b := testControlPair(t)
	// Larger than any read buffer a receiver could size without asking.
	want := bytes.Repeat([]byte("x"), 100<<10)
	if err := a.send(want); err != nil {
		t.Fatal(err)
	}
	if got := receive(t, b); !bytes.Equal(got, want) {
		t.Errorf("receive() = %d bytes, want %d", len(got), len(want))
	}
}

func TestControlEOF(t *testing.T) {
	a, b := testControlPair(t)
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := b.receive(); !errors.Is(err, io.EOF) {
		t.Errorf("receive() = %v, want %v", err, io.EOF)
	}
}

func TestInheritControl(t *testing.T) {
	a, b := testControlPair(t)
	f, err := a.File()
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	c, err := inheritControl(f)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.send([]byte("copy")); err != nil {
		t.Fatal(err)
	}
	if got := receive(t, b); string(got) != "copy" {
		t.Errorf("receive() = %q, want %q", got, "copy")
	}
}

func TestInheritControl_StreamSocket(t *testing.T) {
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fds[1])
	f := os.NewFile(uintptr(fds[0]), "stream")
	defer f.Close()
	if _, err := inheritControl(f); !errors.Is(err, ErrInvalidControl) {
		t.Errorf("inheritControl() = %v, want %v", err, ErrInvalidControl)
	}
}

func TestInheritControl_NotASocket(t *testing.T) {
	f, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := inheritControl(f); !errors.Is(err, ErrInvalidControl) {
		t.Errorf("inheritControl() = %v, want %v", err, ErrInvalidControl)
	}
}
