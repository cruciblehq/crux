package control

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestServerCgroup(t *testing.T) {
	if got := ServerCgroup("/crux.acme.shop.1.0.0/web/api-1/main"); got != "/crux.acme.shop.1.0.0/web/api-1/main/server" {
		t.Errorf("ServerCgroup() = %q, want %q", got, "/crux.acme.shop.1.0.0/web/api-1/main/server")
	}
}

func socketFile(t *testing.T, network string) *os.File {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "journal")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	addr := &net.UnixAddr{Name: filepath.Join(dir, "s"), Net: network}
	var conn *net.UnixConn
	if network == "unixgram" {
		l, err := net.ListenUnixgram(network, addr)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { l.Close() })
		conn, err = net.DialUnix(network, nil, addr)
		if err != nil {
			t.Fatal(err)
		}
	} else {
		l, err := net.ListenUnix(network, addr)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { l.Close() })
		conn, err = net.DialUnix(network, nil, addr)
		if err != nil {
			t.Fatal(err)
		}
	}
	defer conn.Close()
	f, err := conn.File()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

func TestJournalOf(t *testing.T) {
	conn, err := journalOf(socketFile(t, "unixgram"))
	if err != nil {
		t.Fatalf("journalOf() = %v, want nil", err)
	}
	conn.Close()
}

func TestJournalOfStreamSocket(t *testing.T) {
	if _, err := journalOf(socketFile(t, "unix")); !errors.Is(err, ErrInvalidJournal) {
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
