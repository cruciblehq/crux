package workload

import (
	"os"
	"testing"

	"github.com/cruciblehq/spec/manifest"
	"github.com/cruciblehq/spec/workload"
)

var (
	testBlueprint = manifest.BlueprintID{Name: "acme/shop", Version: "1.0.0"}
	testReplica   = manifest.Replica{ID: "api-1", Service: "api"}
	testWorker    = manifest.Worker{Name: "main"}
)

func testIdentity() workload.Identity {
	return workload.Identity{
		Blueprint: testBlueprint,
		Service:   "api",
		Replica:   "api-1",
		Worker:    "main",
	}
}

func newServer(t *testing.T) *Server {
	t.Helper()
	// Socket paths are limited to about 100 bytes, which t.TempDir can exceed.
	base, err := os.MkdirTemp("/tmp", "wl")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(base) })
	s, err := NewServer(base)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestNewServerEmptiesDir(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/left", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := NewServer(dir)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(s.Dir())
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("entries = %d, want 0, since sockets do not outlive the agent", len(entries))
	}
}

func TestServerOpen(t *testing.T) {
	s := newServer(t)
	sock, err := s.Open(testBlueprint, testReplica, testWorker, func() string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	defer sock.Close()
	if sock.identity != testIdentity() {
		t.Errorf("identity = %+v, want %+v", sock.identity, testIdentity())
	}
}

func TestServerOpen_InvalidIdentity(t *testing.T) {
	if _, err := newServer(t).Open(manifest.BlueprintID{}, testReplica, testWorker, nil); err == nil {
		t.Error("Open() = nil, want error")
	}
}
