package crex

import "testing"

func TestDetailText(t *testing.T) {
	d := detail{
		key:   "attempts",
		value: 3,
	}
	if got, want := d.text(), "3"; got != want {
		t.Errorf("text() = %q, want %q", got, want)
	}
}

func TestDetailRedactedPrivate(t *testing.T) {
	d := detail{
		key:   "path",
		value: "/home/someone",
	}
	if got, want := d.redacted(), redactedMarker; got != want {
		t.Errorf("redacted() = %q, want %q", got, want)
	}
}

func TestDetailRedactedSafe(t *testing.T) {
	d := detail{
		key:   "attempts",
		value: Safe(3),
	}
	if got, want := d.redacted(), "3"; got != want {
		t.Errorf("redacted() = %q, want %q", got, want)
	}
}
