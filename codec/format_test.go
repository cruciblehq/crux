package codec

import "testing"

func TestFormat_String(t *testing.T) {
	if got, want := YAML.String(), "yaml"; got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
}
