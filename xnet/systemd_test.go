package xnet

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

// Set to the number of sockets in the copy of a test that gets them as
// systemd passes them, from file descriptor 3.
const systemdChildEnv = "XNET_TEST_SYSTEMD_SOCKETS"

// systemd sets LISTEN_PID to the process it starts, so the files are passed
// to a new process, which sets it to its own ID.
func runWithSystemdFiles(t *testing.T, test string, files ...*os.File) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("Windows passes no descriptors to a process it starts")
	}
	cmd := exec.Command(os.Args[0], fmt.Sprintf("-test.run=^%s$", test))
	cmd.Env = append(os.Environ(), fmt.Sprintf("%s=%d", systemdChildEnv, len(files)))
	cmd.ExtraFiles = files
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("child = %v\n%s", err, out)
	}
}

func listenerFile(t *testing.T) *os.File {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	f, err := ln.(*net.TCPListener).File()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

// Whether this is the copy of a test that gets systemd's files, which it then
// expects for this process.
func systemdChild(t *testing.T) bool {
	t.Helper()
	count := os.Getenv(systemdChildEnv)
	if count == "" {
		return false
	}
	t.Setenv(listenPidEnv, strconv.Itoa(os.Getpid()))
	t.Setenv(listenFDsEnv, count)
	return true
}

func TestSystemdListeners(t *testing.T) {
	if !systemdChild(t) {
		runWithSystemdFiles(t, "TestSystemdListeners", listenerFile(t), listenerFile(t))
		return
	}
	listeners, err := SystemdListeners()
	if err != nil {
		t.Fatalf("SystemdListeners() = %v", err)
	}
	for _, ln := range listeners {
		ln.Close()
	}
	if len(listeners) != 2 {
		t.Errorf("SystemdListeners() = %d listeners, want 2", len(listeners))
	}
	if v, ok := os.LookupEnv(listenFDsEnv); ok {
		t.Errorf("%s = %q, want it removed", listenFDsEnv, v)
	}
}

func TestSystemdListeners_NotListening(t *testing.T) {
	if !systemdChild(t) {
		f, err := os.Open(os.DevNull)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		runWithSystemdFiles(t, "TestSystemdListeners_NotListening", f)
		return
	}
	if _, err := SystemdListeners(); !errors.Is(err, ErrInvalidSocket) {
		t.Errorf("SystemdListeners() = %v, want %v", err, ErrInvalidSocket)
	}
}

func TestSystemdListeners_OtherProcess(t *testing.T) {
	t.Setenv(listenPidEnv, strconv.Itoa(os.Getpid()+1))
	t.Setenv(listenFDsEnv, "1")
	listeners, err := SystemdListeners()
	if err != nil || listeners != nil {
		t.Fatalf("SystemdListeners() = %v, %v, want nil, nil", listeners, err)
	}
	if v, ok := os.LookupEnv(listenFDsEnv); ok {
		t.Errorf("%s = %q, want it removed", listenFDsEnv, v)
	}
}

func TestSystemdListeners_InvalidCount(t *testing.T) {
	t.Setenv(listenPidEnv, strconv.Itoa(os.Getpid()))
	t.Setenv(listenFDsEnv, "many")
	if _, err := SystemdListeners(); !errors.Is(err, ErrInvalidSocket) {
		t.Errorf("SystemdListeners() = %v, want %v", err, ErrInvalidSocket)
	}
}
