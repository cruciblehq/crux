package xos

import (
	"bytes"
	"io"
	"testing"

	"golang.org/x/sys/unix"
)

func TestSealedMemoryFile(t *testing.T) {
	f, err := SealedMemoryFile("test", []byte("entry"))
	if err != nil {
		t.Fatalf("SealedMemoryFile() = %v", err)
	}
	defer f.Close()
	seals, err := unix.FcntlInt(f.Fd(), unix.F_GET_SEALS, 0)
	if err != nil {
		t.Fatal(err)
	}
	if seals&fullSeals != fullSeals {
		t.Errorf("seals = %#x, want %#x", seals, fullSeals)
	}
	got, err := io.ReadAll(io.NewSectionReader(f, 0, 16))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, []byte("entry")) {
		t.Errorf("content = %q, want %q", got, "entry")
	}
	if _, err := f.Write([]byte("more")); err == nil {
		t.Error("Write() = nil, want the seals to refuse it")
	}
}
