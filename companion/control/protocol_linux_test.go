//go:build linux

package control

import (
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/cruciblehq/crux/xnet"
)

// Set in the child process that TestInherit starts with the files a companion
// is handed.
const inheritChildEnv = "CONTROL_TEST_INHERIT_CHILD"

func pairFile(t *testing.T, typ xnet.SocketType) *os.File {
	t.Helper()
	a, b, err := xnet.Pair(typ)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	t.Cleanup(func() { b.Close() })
	f, err := a.File()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

func TestJournalOf(t *testing.T) {
	conn, err := journalOf(pairFile(t, xnet.SocketDatagram))
	if err != nil {
		t.Fatalf("journalOf() = %v, want nil", err)
	}
	conn.Close()
}

func TestJournalOfStreamSocket(t *testing.T) {
	if _, err := journalOf(pairFile(t, xnet.SocketStream)); !errors.Is(err, ErrInvalidJournal) {
		t.Errorf("journalOf() = %v, want %v", err, ErrInvalidJournal)
	}
}

func TestJournalOfNotASocket(t *testing.T) {
	f, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := journalOf(f); !errors.Is(err, ErrInvalidJournal) {
		t.Errorf("journalOf() = %v, want %v", err, ErrInvalidJournal)
	}
}

func TestInherit(t *testing.T) {
	if os.Getenv(inheritChildEnv) != "" {
		useInheritedFiles(t)
		return
	}
	agent, own := testPair(t)
	ownFile, err := own.File()
	if err != nil {
		t.Fatal(err)
	}
	defer ownFile.Close()
	// Socket paths are limited to about 100 bytes, which t.TempDir can exceed.
	dir, err := os.MkdirTemp("/tmp", "inherit")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	listenerPath := filepath.Join(dir, "listener")
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: listenerPath, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	listenerFile, err := listener.File()
	if err != nil {
		t.Fatal(err)
	}
	defer listenerFile.Close()
	journalAddr := &net.UnixAddr{Name: filepath.Join(dir, "journal"), Net: "unixgram"}
	journal, err := net.ListenUnixgram("unixgram", journalAddr)
	if err != nil {
		t.Fatal(err)
	}
	defer journal.Close()
	journalConn, err := net.DialUnix("unixgram", nil, journalAddr)
	if err != nil {
		t.Fatal(err)
	}
	defer journalConn.Close()
	journalFile, err := journalConn.File()
	if err != nil {
		t.Fatal(err)
	}
	defer journalFile.Close()

	// A child's descriptor is 3 plus the file's index in ExtraFiles.
	files := make([]*os.File, 3)
	files[ListenerFD-3] = listenerFile
	files[ConnFD-3] = ownFile
	files[JournalFD-3] = journalFile
	cmd := exec.Command(os.Args[0], "-test.run=^TestInherit$")
	cmd.Env = append(os.Environ(), inheritChildEnv+"=1")
	cmd.ExtraFiles = files
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("child = %v\n%s", err, out)
	}

	r, err := agent.ReceiveReport()
	if err != nil {
		t.Fatalf("ReceiveReport() = %v", err)
	}
	if r != validReport() {
		t.Errorf("report = %+v, want %+v", r, validReport())
	}
	buf := make([]byte, 512)
	n, err := journal.Read(buf)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(buf[:n]); got != listenerPath {
		t.Errorf("inherited listener = %q, want %q", got, listenerPath)
	}
}

func useInheritedFiles(t *testing.T) {
	ctl, listener, err := Inherit()
	if err != nil {
		t.Fatalf("Inherit() = %v", err)
	}
	defer ctl.Close()
	defer listener.Close()
	journal, err := InheritJournal()
	if err != nil {
		t.Fatalf("InheritJournal() = %v", err)
	}
	defer journal.Close()
	if _, err := journal.Write([]byte(listener.Addr().String())); err != nil {
		t.Fatal(err)
	}
	if err := ctl.SendReport(validReport()); err != nil {
		t.Fatal(err)
	}
}
