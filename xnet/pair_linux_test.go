package xnet

import (
	"errors"
	"net"
	"testing"
)

func testPair(t *testing.T, typ SocketType) (*net.UnixConn, *net.UnixConn) {
	t.Helper()
	a, b, err := Pair(typ)
	if err != nil {
		t.Fatalf("Pair() = %v", err)
	}
	t.Cleanup(func() {
		_ = a.Close()
		_ = b.Close()
	})
	return a, b
}

func TestPair(t *testing.T) {
	a, b := testPair(t, SocketSeqpacket)
	if _, err := a.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 16)
	n, err := b.Read(buf)
	if err != nil {
		t.Fatal(err)
	}
	if string(buf[:n]) != "hello" {
		t.Errorf("Read() = %q, want %q", buf[:n], "hello")
	}
}

func TestPair_InvalidType(t *testing.T) {
	if _, _, err := Pair("raw"); !errors.Is(err, ErrInvalidSocketType) {
		t.Errorf("Pair() = %v, want %v", err, ErrInvalidSocketType)
	}
}
