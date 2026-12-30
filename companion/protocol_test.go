package companion

import "testing"

func TestSocketPath(t *testing.T) {
	if SocketPath != "/run/crucible/agent.sock" {
		t.Errorf("SocketPath = %q, want /run/crucible/agent.sock, which is permanent once published", SocketPath)
	}
}

func TestIdentityPath(t *testing.T) {
	if got := IdentityPath(); got != "/identity" {
		t.Errorf("IdentityPath() = %q, want %q", got, "/identity")
	}
}

func TestReadinessPath(t *testing.T) {
	if got := ReadinessPath(); got != "/readiness" {
		t.Errorf("ReadinessPath() = %q, want %q", got, "/readiness")
	}
}
