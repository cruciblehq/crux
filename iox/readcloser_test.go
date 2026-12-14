package iox

import (
	"errors"
	"io"
	"strings"
	"testing"
)

func TestReadCloserRead(t *testing.T) {
	rc := NewReadCloser(strings.NewReader("data"), func() error { return nil })

	data, err := io.ReadAll(rc)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "data" {
		t.Errorf("ReadAll() = %q, want %q", data, "data")
	}
}

func TestReadCloserCloseOnce(t *testing.T) {
	calls := 0
	failure := errors.New("failure")
	rc := NewReadCloser(strings.NewReader(""), func() error {
		calls++
		return failure
	})

	if err := rc.Close(); !errors.Is(err, failure) {
		t.Errorf("Close() = %v, want %v", err, failure)
	}
	if err := rc.Close(); !errors.Is(err, failure) {
		t.Errorf("second Close() = %v, want %v", err, failure)
	}
	if calls != 1 {
		t.Errorf("calls = %d, want 1", calls)
	}
}
