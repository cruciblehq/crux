package main

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"testing"
)

func TestListenPort(t *testing.T) {
	t.Setenv("LISTEN_PID", "")
	t.Setenv("LISTEN_FDS", "")
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := free.Addr().(*net.TCPAddr).Port
	free.Close()

	ln, err := listen(port)
	if err != nil {
		t.Fatalf("listen() = %v, want nil", err)
	}
	defer ln.Close()
	if got := ln.Addr().(*net.TCPAddr).Port; got != port {
		t.Errorf("port = %d, want %d", got, port)
	}
}

func TestInheritListenerOtherProcess(t *testing.T) {
	t.Setenv("LISTEN_PID", strconv.Itoa(os.Getpid()+1))
	t.Setenv("LISTEN_FDS", "1")

	ln, err := inheritListener()
	if err != nil || ln != nil {
		t.Fatalf("inheritListener() = %v, %v, want nil, nil", ln, err)
	}
	if v, ok := os.LookupEnv("LISTEN_FDS"); ok {
		t.Errorf("LISTEN_FDS = %q, want it removed", v)
	}
}

func TestInheritListenerSocketCount(t *testing.T) {
	if count := os.Getenv(systemdChildEnv); count != "" {
		t.Setenv("LISTEN_PID", strconv.Itoa(os.Getpid()))
		t.Setenv("LISTEN_FDS", count)
		if _, err := inheritListener(); !errors.Is(err, errInvalidSocket) {
			t.Errorf("inheritListener() = %v, want %v", err, errInvalidSocket)
		}
		return
	}
	runWithSystemdSockets(t, "TestInheritListenerSocketCount", 2)
}

// Set to the number of sockets in the copy of a test that gets them as
// systemd passes them, from file descriptor 3.
const systemdChildEnv = "CRUXD_TEST_SYSTEMD_SOCKETS"

// systemd sets LISTEN_PID to the process it starts, so the sockets are passed
// to a new process, which sets it to its own ID.
func runWithSystemdSockets(t *testing.T, test string, count int) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("Windows passes no descriptors to a process it starts")
	}
	var files []*os.File
	for range count {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer ln.Close()
		f, err := ln.(*net.TCPListener).File()
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		files = append(files, f)
	}
	cmd := exec.Command(os.Args[0], fmt.Sprintf("-test.run=^%s$", test))
	cmd.Env = append(os.Environ(), fmt.Sprintf("%s=%d", systemdChildEnv, count))
	cmd.ExtraFiles = files
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("child = %v\n%s", err, out)
	}
}
