package xnet

import (
	"errors"
	"os"
	"testing"
)

func TestFileUnixConn(t *testing.T) {
	a, b := testPair(t, SocketDatagram)
	f, err := a.File()
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	conn, err := FileUnixConn(f, SocketDatagram)
	if err != nil {
		t.Fatalf("FileUnixConn() = %v", err)
	}
	defer conn.Close()
	if _, err := conn.Write([]byte("copy")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 16)
	n, err := b.Read(buf)
	if err != nil {
		t.Fatal(err)
	}
	if string(buf[:n]) != "copy" {
		t.Errorf("Read() = %q, want %q", buf[:n], "copy")
	}
}

func TestFileUnixConn_OtherType(t *testing.T) {
	a, _ := testPair(t, SocketStream)
	f, err := a.File()
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := FileUnixConn(f, SocketSeqpacket); !errors.Is(err, ErrInvalidSocket) {
		t.Errorf("FileUnixConn() = %v, want %v", err, ErrInvalidSocket)
	}
}

func TestFileUnixConn_NotASocket(t *testing.T) {
	f, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := FileUnixConn(f, SocketDatagram); !errors.Is(err, ErrInvalidSocket) {
		t.Errorf("FileUnixConn() = %v, want %v", err, ErrInvalidSocket)
	}
}

func TestFileUnixConn_InvalidType(t *testing.T) {
	f, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := FileUnixConn(f, "raw"); !errors.Is(err, ErrInvalidSocketType) {
		t.Errorf("FileUnixConn() = %v, want %v", err, ErrInvalidSocketType)
	}
}
