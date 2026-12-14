package iox

import (
	"slices"
	"testing"
)

func TestLineWriter(t *testing.T) {
	var lines []string
	w := NewLineWriter(func(line string) { lines = append(lines, line) })

	if _, err := w.Write([]byte("one\ntw")); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("o\n\nthree")); err != nil {
		t.Fatal(err)
	}

	want := []string{"one", "two", ""}
	if !slices.Equal(lines, want) {
		t.Errorf("lines = %q, want %q", lines, want)
	}
}
