package containerd

import "testing"

func TestNewRestartBackoff(t *testing.T) {
	restarts, err := newRestartBackoff()
	if err != nil {
		t.Fatalf("newRestartBackoff() = %v", err)
	}
	if got := restarts.Next(0); got != 0 {
		t.Errorf("first delay = %v, want 0", got)
	}
	if got := restarts.Next(0); got != minRestartDelay {
		t.Errorf("second delay = %v, want %v", got, minRestartDelay)
	}
}

func TestStopSupervisionWithoutSupervisors(t *testing.T) {
	(&blueprint{}).stopSupervision()
}
