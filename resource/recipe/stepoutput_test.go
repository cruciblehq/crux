package recipe

import (
	"fmt"
	"slices"
	"testing"
)

func TestStepOutputKeepsWholeLines(t *testing.T) {
	var out stepOutput
	w := out.writer(logStreamStdout)

	if _, err := w.Write([]byte("hello ")); err != nil {
		t.Fatal(err)
	}
	if len(out.lines) != 0 {
		t.Fatalf("lines = %v after a partial line, want none", out.lines)
	}
	if _, err := w.Write([]byte("world\n\nsecond\n")); err != nil {
		t.Fatal(err)
	}

	want := []outputLine{
		{stream: logStreamStdout, text: "hello world"},
		{stream: logStreamStdout, text: "second"},
	}
	if !slices.Equal(out.lines, want) {
		t.Errorf("lines = %v, want %v, without the empty line", out.lines, want)
	}
}

func TestStepOutputKeepsLastLines(t *testing.T) {
	var out stepOutput
	w := out.writer(logStreamStderr)
	for i := range keptOutputLines + 5 {
		fmt.Fprintf(w, "line %d\n", i)
	}

	if len(out.lines) != keptOutputLines {
		t.Fatalf("len(lines) = %d, want %d", len(out.lines), keptOutputLines)
	}
	if first := out.lines[0]; first.text != "line 5" {
		t.Errorf("first line = %q, want %q", first.text, "line 5")
	}
}
