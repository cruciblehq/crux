package xio

import (
	"bytes"
	"testing"
)

func TestNopWriteCloser(t *testing.T) {
	var buf bytes.Buffer
	w := NopWriteCloser(&buf)
	if _, err := w.Write([]byte("kept")); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Errorf("Close() = %v, want nil", err)
	}
	if buf.String() != "kept" {
		t.Errorf("written = %q, want %q", buf.String(), "kept")
	}
}
