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

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest/bundle"
	"github.com/cruciblehq/crux/worker"
	"github.com/cruciblehq/crux/worker/control"
)

var (
	testBlueprint = bundle.BlueprintID{Name: "acme/shop", Version: "1.0.0"}
	testReplica   = bundle.Replica{ID: "api-1", Service: "api"}
	testWorker    = bundle.Worker{Name: "main"}
)

// The last ID of the first block the agent assigns.
const testServerID uint32 = 131071

func testIdentity() worker.Identity {
	return worker.Identity{
		Blueprint: testBlueprint,
		Service:   "api",
		Replica:   "api-1",
		Worker:    "main",
	}
}

func ignoreReport(control.Report) {}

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

func newConnectorWithJournal(t *testing.T, program string) (*Connector, <-chan []byte) {
	t.Helper()
	// Socket paths are limited to about 100 bytes, which t.TempDir can exceed.
	base, err := os.MkdirTemp("/tmp", "wl")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(base) })
	journal, entries := testJournal(t)
	o, err := openJournaledConnector(base, program, nil, journal, slog.New(slog.NewTextHandler(testLog{t}, nil)))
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

func newConnector(t *testing.T, program string) *Connector {
	t.Helper()
	o, _ := newConnectorWithJournal(t, program)
	return o
}

func TestNewConnectorEmptiesDir(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/left", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	o, err := OpenConnector(dir, "/usr/local/bin/cruxw", nil, nil)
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

func TestConnectorOpen(t *testing.T) {
	cg := workerCgroup(t)
	sock, err := newConnector(t, serverProgram(t)).Open(testBlueprint, testReplica, testWorker, cg, testServerID, ignoreReport)
	if err != nil {
		t.Fatal(err)
	}
	defer sock.Close()
	if sock.assigned.Identity != testIdentity() {
		t.Errorf("identity = %+v, want %+v", sock.assigned.Identity, testIdentity())
	}
}

func TestConnectorOpen_Root(t *testing.T) {
	if _, err := newConnector(t, "/usr/local/bin/cruxw").Open(testBlueprint, testReplica, testWorker, "/crux/worker", 0, ignoreReport); !errors.Is(err, ErrInvalidUserID) {
		t.Errorf("Open() = %v, want %v", err, ErrInvalidUserID)
	}
}

func TestConnectorOpen_NoReportFunction(t *testing.T) {
	_, err := newConnector(t, "/usr/local/bin/cruxw").Open(testBlueprint, testReplica, testWorker, "/crux/worker", testServerID, nil)
	if err == nil {
		t.Fatal("Open() = nil, want an error")
	}
	if got := crex.BlameOf(err); got != crex.BlameDeveloper {
		t.Errorf("blame = %q, want %q", got, crex.BlameDeveloper)
	}
}

func TestConnectorOpen_InvalidIdentity(t *testing.T) {
	if _, err := newConnector(t, "/usr/local/bin/cruxw").Open(bundle.BlueprintID{}, testReplica, testWorker, "/crux/worker", testServerID, ignoreReport); !errors.Is(err, control.ErrInvalidAssignment) {
		t.Errorf("Open() = %v, want %v", err, control.ErrInvalidAssignment)
	}
}

func TestConnectorOpen_InvalidCgroup(t *testing.T) {
	if _, err := newConnector(t, "/usr/local/bin/cruxw").Open(testBlueprint, testReplica, testWorker, "crux/worker", testServerID, ignoreReport); !errors.Is(err, control.ErrInvalidAssignment) {
		t.Errorf("Open() = %v, want %v", err, control.ErrInvalidAssignment)
	}
}

func TestDialJournal(t *testing.T) {
	o, entries := newConnectorWithJournal(t, "/usr/local/bin/cruxw")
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
	o, err := openJournaledConnector(t.TempDir(), "/usr/local/bin/cruxw", nil, filepath.Join(t.TempDir(), "missing"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := o.dialJournal(); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("dialJournal() = %v, want %v", err, os.ErrNotExist)
	}
}
