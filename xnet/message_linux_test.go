package xnet

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func testFile(t *testing.T, content string) *os.File {
	t.Helper()
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

func TestSendFiles(t *testing.T) {
	a, b := testPair(t, SocketSeqpacket)
	if err := SendFiles(a, []byte("files"), testFile(t, "one"), testFile(t, "two")); err != nil {
		t.Fatalf("SendFiles() = %v", err)
	}
	msg, files, err := ReceiveFiles(b, 2)
	if err != nil {
		t.Fatalf("ReceiveFiles() = %v", err)
	}
	if string(msg) != "files" || len(files) != 2 {
		t.Fatalf("ReceiveFiles() = %q with %d files, want %q with 2", msg, len(files), "files")
	}
	for i, want := range []string{"one", "two"} {
		got, err := io.ReadAll(files[i])
		files[i].Close()
		if err != nil || string(got) != want {
			t.Errorf("file %d = %q, %v, want %q", i, got, err, want)
		}
	}
}

func TestSendFiles_ConnectedDatagram(t *testing.T) {
	a, b := testPair(t, SocketDatagram)
	if err := SendFiles(a, nil, testFile(t, "entry")); err != nil {
		t.Fatalf("SendFiles() = %v", err)
	}
	msg, files, err := ReceiveFiles(b, 1)
	if err != nil {
		t.Fatalf("ReceiveFiles() = %v", err)
	}
	defer files[0].Close()
	if len(msg) != 0 || len(files) != 1 {
		t.Errorf("ReceiveFiles() = %q with %d files, want no bytes and 1 file", msg, len(files))
	}
}

func TestReceiveFiles_ClosedOnExec(t *testing.T) {
	a, b := testPair(t, SocketSeqpacket)
	if err := SendFiles(a, []byte("x"), testFile(t, "one")); err != nil {
		t.Fatal(err)
	}
	_, files, err := ReceiveFiles(b, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer files[0].Close()
	flags, err := unix.FcntlInt(files[0].Fd(), unix.F_GETFD, 0)
	if err != nil {
		t.Fatal(err)
	}
	if flags&unix.FD_CLOEXEC == 0 {
		t.Error("descriptor is not closed on exec")
	}
}

func TestReceiveFiles_WholeLargeMessage(t *testing.T) {
	a, b := testPair(t, SocketSeqpacket)
	// Larger than any read buffer a receiver could size without asking.
	want := bytes.Repeat([]byte("x"), 100<<10)
	if err := SendFiles(a, want); err != nil {
		t.Fatal(err)
	}
	got, _, err := ReceiveFiles(b, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("ReceiveFiles() = %d bytes, want %d", len(got), len(want))
	}
}

func TestReceiveFiles_TooManyFiles(t *testing.T) {
	a, b := testPair(t, SocketSeqpacket)
	if err := SendFiles(a, []byte("x"), testFile(t, "one"), testFile(t, "two")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ReceiveFiles(b, 1); !errors.Is(err, ErrInvalidMessage) {
		t.Errorf("ReceiveFiles() = %v, want %v", err, ErrInvalidMessage)
	}
}

func TestReceiveFiles_EOF(t *testing.T) {
	a, b := testPair(t, SocketSeqpacket)
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ReceiveFiles(b, 0); !errors.Is(err, io.EOF) {
		t.Errorf("ReceiveFiles() = %v, want %v", err, io.EOF)
	}
}
