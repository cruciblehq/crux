package crex

import (
	"fmt"
	"testing"
)

func TestSafeFormatsAsUnmarked(t *testing.T) {
	if got, want := fmt.Sprintf("%q %d %5.1f", Safe("a"), Safe(2), Safe(1.5)), `"a" 2   1.5`; got != want {
		t.Errorf("Sprintf() = %q, want %q", got, want)
	}
}
