package main

import (
	"bytes"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/cruciblehq/crux/xnet"
)

func journalPair(t *testing.T) (*journalWriter, *net.UnixConn) {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "journal")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	addr := &net.UnixAddr{Name: filepath.Join(dir, "socket"), Net: "unixgram"}
	server, err := net.ListenUnixgram("unixgram", addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { server.Close() })
	client, err := net.DialUnix("unixgram", nil, addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() })
	return newJournalWriter(client), server
}

func TestJournalWriterDatagram(t *testing.T) {
	w, server := journalPair(t)
	entry := []byte("MESSAGE=hello\n")
	if n, err := w.Write(entry); err != nil || n != len(entry) {
		t.Fatalf("Write() = %d, %v, want %d, nil", n, err, len(entry))
	}
	buf := make([]byte, 1024)
	n, err := server.Read(buf)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(buf[:n], entry) {
		t.Errorf("entry = %q, want %q", buf[:n], entry)
	}
}

func TestJournalWriterMemfd(t *testing.T) {
	w, server := journalPair(t)
	// Larger than any datagram a Unix socket takes.
	entry := append([]byte("MESSAGE="), bytes.Repeat([]byte("x"), 8<<20)...)
	if n, err := w.Write(entry); err != nil || n != len(entry) {
		t.Fatalf("Write() = %d, %v, want %d, nil", n, err, len(entry))
	}
	_, files, err := xnet.ReceiveFiles(server, 1)
	if err != nil || len(files) != 1 {
		t.Fatalf("ReceiveFiles() = %d files, %v, want 1, nil", len(files), err)
	}
	f := files[0]
	defer f.Close()
	seals, err := unix.FcntlInt(f.Fd(), unix.F_GET_SEALS, 0)
	if err != nil {
		t.Fatal(err)
	}
	if seals&unix.F_SEAL_WRITE == 0 {
		t.Errorf("seals = %#x, want F_SEAL_WRITE set", seals)
	}
	// The descriptor shares its offset with the writer, which left it at the
	// end; journald maps the file instead.
	got, err := io.ReadAll(io.NewSectionReader(f, 0, int64(len(entry))+1))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, entry) {
		t.Errorf("entry has %d bytes, want the %d written", len(got), len(entry))
	}
}
