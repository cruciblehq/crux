package agent

import "testing"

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
