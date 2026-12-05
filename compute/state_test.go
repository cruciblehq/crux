package compute

import "testing"

func TestInstanceStateString(t *testing.T) {
	if got, want := StateNotCreated.String(), "not created"; got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
}
