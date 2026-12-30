//go:build linux

package control

import (
	"bytes"
	"errors"
	"io"
	"maps"
	"net/netip"
	"os"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/cruciblehq/crux/codec"
	"github.com/cruciblehq/crux/companion"
	"github.com/cruciblehq/crux/crex"
)

func testPair(t *testing.T) (*Conn, *Conn) {
	t.Helper()
	a, b, err := Pair()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = a.Close()
		_ = b.Close()
	})
	return a, b
}

func receive(t *testing.T, c *Conn) []byte {
	t.Helper()
	msg, _, err := c.receive(0)
	if err != nil {
		t.Fatal(err)
	}
	return msg
}

func TestConnSendReceive(t *testing.T) {
	a, b := testPair(t)
	if err := a.send([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	if got := receive(t, b); string(got) != "hello" {
		t.Errorf("receive() = %q, want %q", got, "hello")
	}
}

func TestConnKeepsBoundaries(t *testing.T) {
	a, b := testPair(t)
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

func TestConnLargeMessage(t *testing.T) {
	a, b := testPair(t)
	// Larger than any read buffer a receiver could size without asking.
	want := bytes.Repeat([]byte("x"), 100<<10)
	if err := a.send(want); err != nil {
		t.Fatal(err)
	}
	if got := receive(t, b); !bytes.Equal(got, want) {
		t.Errorf("receive() = %d bytes, want %d", len(got), len(want))
	}
}

func TestConnEOF(t *testing.T) {
	a, b := testPair(t)
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	if _, _, err := b.receive(0); !errors.Is(err, io.EOF) {
		t.Errorf("receive() = %v, want %v", err, io.EOF)
	}
}

func TestInheritConn(t *testing.T) {
	a, b := testPair(t)
	f, err := a.File()
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	c, err := inheritConn(f)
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

func TestInheritConn_StreamSocket(t *testing.T) {
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fds[1])
	f := os.NewFile(uintptr(fds[0]), "stream")
	defer f.Close()
	if _, err := inheritConn(f); !errors.Is(err, ErrInvalidConn) {
		t.Errorf("inheritConn() = %v, want %v", err, ErrInvalidConn)
	}
}

func TestInheritConn_NotASocket(t *testing.T) {
	f, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := inheritConn(f); !errors.Is(err, ErrInvalidConn) {
		t.Errorf("inheritConn() = %v, want %v", err, ErrInvalidConn)
	}
}

func TestConnSendEmpty(t *testing.T) {
	a, _ := testPair(t)
	if err := a.send(nil); !errors.Is(err, ErrInvalidMessage) {
		t.Errorf("send() = %v, want %v", err, ErrInvalidMessage)
	}
}

func TestReceiveAssignment(t *testing.T) {
	a, b := testPair(t)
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
	a, b := testPair(t)
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := b.ReceiveAssignment(); !errors.Is(err, io.EOF) {
		t.Errorf("ReceiveAssignment() = %v, want %v", err, io.EOF)
	}
}

func TestReceiveAssignment_NotAnAssignment(t *testing.T) {
	a, b := testPair(t)
	if err := a.send([]byte("not an assignment")); err != nil {
		t.Fatal(err)
	}
	if _, err := b.ReceiveAssignment(); !errors.Is(err, ErrInvalidAssignment) {
		t.Errorf("ReceiveAssignment() = %v, want %v", err, ErrInvalidAssignment)
	}
}

func TestSendAssignment_Invalid(t *testing.T) {
	a, _ := testPair(t)
	invalid := validAssignment()
	invalid.Cgroup = "crux/worker"
	if err := a.SendAssignment(invalid); !errors.Is(err, ErrInvalidAssignment) {
		t.Errorf("SendAssignment() = %v, want %v", err, ErrInvalidAssignment)
	}
}

func TestReceiveAssignment_Invalid(t *testing.T) {
	a, b := testPair(t)
	invalid := validAssignment()
	invalid.Cgroup = "crux/worker"
	msg, err := codec.Encode(invalid, messageFormat)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.send(msg); err != nil {
		t.Fatal(err)
	}
	if _, err := b.ReceiveAssignment(); !errors.Is(err, ErrInvalidAssignment) {
		t.Errorf("ReceiveAssignment() = %v, want %v", err, ErrInvalidAssignment)
	}
}

func validReport() Report {
	return Report{
		Cgroup: "/crux/worker/container",
		Readiness: companion.WorkerReadiness{
			State: companion.WorkerReadinessReady,
		},
	}
}

func TestReceiveReport(t *testing.T) {
	a, b := testPair(t)
	if err := b.SendReport(validReport()); err != nil {
		t.Fatal(err)
	}
	got, err := a.ReceiveReport()
	if err != nil {
		t.Fatal(err)
	}
	if got != validReport() {
		t.Errorf("ReceiveReport() = %+v, want %+v", got, validReport())
	}
}

func TestReceiveReport_Closed(t *testing.T) {
	a, b := testPair(t)
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := a.ReceiveReport(); !errors.Is(err, io.EOF) {
		t.Errorf("ReceiveReport() = %v, want %v", err, io.EOF)
	}
}

func TestReceiveReport_NotAReport(t *testing.T) {
	a, b := testPair(t)
	if err := b.send([]byte("not a report")); err != nil {
		t.Fatal(err)
	}
	_, err := a.ReceiveReport()
	if !errors.Is(err, ErrInvalidReport) {
		t.Errorf("ReceiveReport() = %v, want %v", err, ErrInvalidReport)
	}
	if got := crex.BlameOf(err); got != crex.BlameDeveloper {
		t.Errorf("blame = %q, want %q", got, crex.BlameDeveloper)
	}
}

func TestSendReport_Invalid(t *testing.T) {
	_, b := testPair(t)
	invalid := validReport()
	invalid.Cgroup = "crux/worker"
	if err := b.SendReport(invalid); !errors.Is(err, ErrInvalidReport) {
		t.Errorf("SendReport() = %v, want %v", err, ErrInvalidReport)
	}
}

func validNames() Names {
	return Names{
		Addresses: map[string]netip.Addr{
			"sql.db.internal.": netip.MustParseAddr("fd12:3456:789a:ffff::1"),
		},
	}
}

func testSockets(t *testing.T) (*os.File, *os.File) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		r.Close()
		w.Close()
	})
	return r, w
}

func TestReceiveNames(t *testing.T) {
	a, b := testPair(t)
	packet, stream := testSockets(t)
	if err := a.SendNames(validNames(), packet, stream); err != nil {
		t.Fatal(err)
	}
	got, gotPacket, gotStream, err := b.ReceiveNames()
	if err != nil {
		t.Fatal(err)
	}
	defer gotPacket.Close()
	defer gotStream.Close()
	if !maps.Equal(got.Addresses, validNames().Addresses) {
		t.Errorf("ReceiveNames() = %v, want %v", got.Addresses, validNames().Addresses)
	}
	if gotPacket.Fd() == packet.Fd() || gotStream.Fd() == stream.Fd() {
		t.Error("ReceiveNames() returned the sender's descriptors, want copies")
	}
}

func TestReceiveNames_Closed(t *testing.T) {
	a, b := testPair(t)
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := b.ReceiveNames(); !errors.Is(err, io.EOF) {
		t.Errorf("ReceiveNames() = %v, want %v", err, io.EOF)
	}
}

func TestReceiveNames_WithoutSockets(t *testing.T) {
	a, b := testPair(t)
	msg, err := codec.Encode(validNames(), messageFormat)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.send(msg); err != nil {
		t.Fatal(err)
	}
	_, _, _, err = b.ReceiveNames()
	if !errors.Is(err, ErrInvalidMessage) {
		t.Errorf("ReceiveNames() = %v, want %v", err, ErrInvalidMessage)
	}
	if got := crex.BlameOf(err); got != crex.BlameDeveloper {
		t.Errorf("blame = %q, want %q", got, crex.BlameDeveloper)
	}
}

func TestSendNames_Invalid(t *testing.T) {
	a, _ := testPair(t)
	packet, stream := testSockets(t)
	names := Names{Addresses: map[string]netip.Addr{"db.example.com.": netip.MustParseAddr("fd12::1")}}
	if err := a.SendNames(names, packet, stream); !errors.Is(err, ErrInvalidNames) {
		t.Errorf("SendNames() = %v, want %v", err, ErrInvalidNames)
	}
}
