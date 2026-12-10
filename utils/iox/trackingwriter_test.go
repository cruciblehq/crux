package iox

import (
	"bytes"
	"errors"
	"testing"
)

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) {
	return 0, errors.New("closed")
}

func TestTrackingWriterWrite(t *testing.T) {
	var buf bytes.Buffer
	w := NewTrackingWriter(&buf)

	if _, err := w.Write([]byte("data")); err != nil {
		t.Fatalf("Write() = %v, want nil", err)
	}
	if !w.Written() {
		t.Error("Written() = false, want true")
	}
	if buf.String() != "data" {
		t.Errorf("written data = %q, want %q", buf.String(), "data")
	}
}

func TestTrackingWriterEmptyWrite(t *testing.T) {
	w := NewTrackingWriter(&bytes.Buffer{})

	if _, err := w.Write(nil); err != nil {
		t.Fatalf("Write() = %v, want nil", err)
	}
	if w.Written() {
		t.Error("Written() = true, want false")
	}
}

func TestTrackingWriterFailedWrite(t *testing.T) {
	w := NewTrackingWriter(failingWriter{})

	if _, err := w.Write([]byte("data")); err == nil {
		t.Fatal("Write() = nil, want an error")
	}
	if w.Written() {
		t.Error("Written() = true, want false")
	}
}
