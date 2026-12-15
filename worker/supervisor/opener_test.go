package supervisor

import (
	"bytes"
	"errors"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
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

func testJournal(t *testing.T) (string, <-chan []byte) {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "journal")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	path := filepath.Join(dir, "socket")
	conn, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: path, Net: "unixgram"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	entries := make(chan []byte, 64)
	go func() {
		buf := make([]byte, 1<<16)
		for {
			n, err := conn.Read(buf)
			if err != nil {
				return
			}
			t.Logf("journal: %q", buf[:n])
			select {
			case entries <- bytes.Clone(buf[:n]):
			default:
			}
		}
	}()
	return path, entries
}

func newOpenerWithJournal(t *testing.T, program string) (*Opener, <-chan []byte) {
	t.Helper()
	// Socket paths are limited to about 100 bytes, which t.TempDir can exceed.
	base, err := os.MkdirTemp("/tmp", "wl")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(base) })
	journal, entries := testJournal(t)
	o, err := NewOpener(base, program, nil, journal, slog.New(slog.NewTextHandler(testLog{t}, nil)))
	if err != nil {
		t.Fatal(err)
	}
	return o, entries
}

type testLog struct {
	t *testing.T
}

func (l testLog) Write(p []byte) (int, error) {
	l.t.Log(strings.TrimSpace(string(p)))
	return len(p), nil
}

func newOpener(t *testing.T, program string) *Opener {
	t.Helper()
	o, _ := newOpenerWithJournal(t, program)
	return o
}

func TestNewOpenerEmptiesDir(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/left", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	o, err := NewOpener(dir, "/usr/local/bin/cruxw", nil, "/run/systemd/journal/socket", nil)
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

func TestDialJournal(t *testing.T) {
	o, entries := newOpenerWithJournal(t, "/usr/local/bin/cruxw")
	f, err := o.dialJournal()
	if err != nil {
		t.Fatalf("dialJournal() = %v, want nil", err)
	}
	defer f.Close()
	if _, err := f.Write([]byte("MESSAGE=hello\n")); err != nil {
		t.Fatal(err)
	}
	if got := string(<-entries); got != "MESSAGE=hello\n" {
		t.Errorf("entry = %q, want %q", got, "MESSAGE=hello\n")
	}
}

func TestDialJournalMissing(t *testing.T) {
	o, err := NewOpener(t.TempDir(), "/usr/local/bin/cruxw", nil, filepath.Join(t.TempDir(), "missing"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := o.dialJournal(); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("dialJournal() = %v, want %v", err, os.ErrNotExist)
	}
}
