package xnet

import (
	"net"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func acceptedPair(t *testing.T) (*net.UnixConn, net.Conn) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "s")
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	client, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() })
	server, err := l.AcceptUnix()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { server.Close() })
	return server, client
}

func TestPeerPidfd(t *testing.T) {
	server, _ := acceptedPair(t)
	pidfd, err := PeerPidfd(server)
	if err != nil {
		t.Skipf("PeerPidfd() = %v; the kernel may predate SO_PEERPIDFD", err)
	}
	defer unix.Close(pidfd)
	if err := unix.PidfdSendSignal(pidfd, 0, nil, 0); err != nil {
		t.Errorf("signal 0 through the pidfd = %v, want it to reach this process", err)
	}
}

func TestPeerPid(t *testing.T) {
	server, _ := acceptedPair(t)
	pid, err := PeerPid(server)
	if err != nil {
		t.Fatalf("PeerPid() = %v", err)
	}
	if pid != os.Getpid() {
		t.Errorf("PeerPid() = %d, want %d, this process", pid, os.Getpid())
	}
}
