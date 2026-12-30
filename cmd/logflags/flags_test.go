package logflags

import (
	"slices"
	"testing"
)

func TestFlagsArgs(t *testing.T) {
	got := Flags{Verbose: true, JSON: true}.Args()
	if want := []string{"--verbose", "--json"}; !slices.Equal(got, want) {
		t.Errorf("Args() = %q, want %q", got, want)
	}
}

func TestFlagsArgsNone(t *testing.T) {
	if got := (Flags{}).Args(); len(got) != 0 {
		t.Errorf("Args() = %q, want none", got)
	}
}
