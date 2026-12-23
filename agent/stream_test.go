package agent

import (
	"errors"
	"testing"
)

func TestStreamValidateReserved(t *testing.T) {
	if err := StreamStdout.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
	if err := StreamStderr.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestStreamValidateCustom(t *testing.T) {
	if err := Stream("progress").Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestStreamValidateEmpty(t *testing.T) {
	if err := Stream("").Validate(); !errors.Is(err, ErrInvalidStream) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidStream)
	}
}

func TestStreamValidateUndefinedReserved(t *testing.T) {
	if err := Stream("<custom>").Validate(); !errors.Is(err, ErrInvalidStream) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidStream)
	}
}

func TestStreamReserved(t *testing.T) {
	cases := []struct {
		stream Stream
		want   bool
	}{
		{StreamStdout, true},
		{StreamStderr, true},
		{"<custom>", true},
		{"<>", false},
		{"stdout", false},
		{"", false},
		{"<", false},
		{"<a", false},
		{"a>", false},
	}
	for _, c := range cases {
		if got := c.stream.Reserved(); got != c.want {
			t.Errorf("Stream(%q).Reserved() = %v, want %v", c.stream, got, c.want)
		}
	}
}
