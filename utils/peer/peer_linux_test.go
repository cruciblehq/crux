package peer

import (
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestCgroup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.sock")
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	client, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	server, err := l.AcceptUnix()
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()

	got, err := Cgroup(server)
	if err != nil {
		t.Fatal(err)
	}
	want, err := readCgroup(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("Cgroup() = %q, want %q, the cgroup of this process", got, want)
	}
}
