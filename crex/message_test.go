package crex

import (
	"fmt"
	"testing"
)

func TestMessageStringWithoutArgs(t *testing.T) {
	m := message{format: "100% done"}
	if got, want := m.String(), "100% done"; got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
}

func TestMessageStringWithArgs(t *testing.T) {
	m := message{
		format: "stage %q has %d steps",
		args:   []any{"build", 3},
	}
	if got, want := m.String(), `stage "build" has 3 steps`; got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
}

func TestMessageRedacted(t *testing.T) {
	m := message{
		format: "stage %q has %d steps",
		args:   []any{"build", Safe(3)},
	}
	if got, want := m.redacted(), "stage <redacted> has 3 steps"; got != want {
		t.Errorf("redacted() = %q, want %q", got, want)
	}
}

func TestMessageEmpty(t *testing.T) {
	if !(message{}).empty() {
		t.Error("empty() = false for a message without text, want true")
	}
	if (message{format: "x"}).empty() {
		t.Error("empty() = true for a message with text, want false")
	}
}

func TestSafeFormatsAsUnmarked(t *testing.T) {
	if got, want := fmt.Sprintf("%q %d %5.1f", Safe("a"), Safe(2), Safe(1.5)), `"a" 2   1.5`; got != want {
		t.Errorf("Sprintf() = %q, want %q", got, want)
	}
}
