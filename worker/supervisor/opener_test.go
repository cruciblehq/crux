package supervisor

import (
	"errors"
	"os"
	"testing"

	"github.com/cruciblehq/crux/manifest"
	"github.com/cruciblehq/crux/worker"
	"github.com/cruciblehq/crux/worker/control"
)

var (
	testBlueprint = manifest.BlueprintID{Name: "acme/shop", Version: "1.0.0"}
	testReplica   = manifest.Replica{ID: "api-1", Service: "api"}
	testWorker    = manifest.Worker{Name: "main"}
)

func testIdentity() worker.Identity {
	return worker.Identity{
		Blueprint: testBlueprint,
		Service:   "api",
		Replica:   "api-1",
		Worker:    "main",
	}
}

func newOpener(t *testing.T, program string) *Opener {
	t.Helper()
	// Socket paths are limited to about 100 bytes, which t.TempDir can exceed.
	base, err := os.MkdirTemp("/tmp", "wl")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(base) })
	o, err := NewOpener(base, program, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func TestNewOpenerEmptiesDir(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/left", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	o, err := NewOpener(dir, "/usr/local/bin/cruxw", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(o.Dir())
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("entries = %d, want 0, since sockets do not outlive the agent", len(entries))
	}
}

func TestOpenerOpen(t *testing.T) {
	cg := workerCgroup(t)
	sock, err := newOpener(t, serverProgram(t)).Open(testBlueprint, testReplica, testWorker, cg)
	if err != nil {
		t.Fatal(err)
	}
	defer sock.Close()
	if sock.assigned.Identity != testIdentity() {
		t.Errorf("identity = %+v, want %+v", sock.assigned.Identity, testIdentity())
	}
}

func TestOpenerOpen_InvalidIdentity(t *testing.T) {
	if _, err := newOpener(t, "/usr/local/bin/cruxw").Open(manifest.BlueprintID{}, testReplica, testWorker, "/crux/worker"); !errors.Is(err, control.ErrInvalidAssignment) {
		t.Errorf("Open() = %v, want %v", err, control.ErrInvalidAssignment)
	}
}

func TestOpenerOpen_InvalidCgroup(t *testing.T) {
	if _, err := newOpener(t, "/usr/local/bin/cruxw").Open(testBlueprint, testReplica, testWorker, "crux/worker"); !errors.Is(err, control.ErrInvalidAssignment) {
		t.Errorf("Open() = %v, want %v", err, control.ErrInvalidAssignment)
	}
}
