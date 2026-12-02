package compute

import "testing"

func TestInstanceStateString(t *testing.T) {
	cases := map[InstanceState]string{
		StateNotCreated:   "not created",
		StateStarted:      "started",
		StateStopped:      "stopped",
		InstanceState(99): "unknown",
	}
	for state, want := range cases {
		if got := state.String(); got != want {
			t.Fatalf("InstanceState(%d).String() = %q, want %q", state, got, want)
		}
	}
}
