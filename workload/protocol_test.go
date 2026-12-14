package workload

import "testing"

func TestSocketPath(t *testing.T) {
	if SocketPath != "/run/crucible/agent.sock" {
		t.Errorf("SocketPath = %q, want /run/crucible/agent.sock, which is permanent once published", SocketPath)
	}
}
