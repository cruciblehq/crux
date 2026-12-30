package xnet

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestListenUnix(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not set the permissions of a socket's file")
	}
	path := filepath.Join(t.TempDir(), "s")
	listener, err := ListenUnix(path, 0o666)
	if err != nil {
		t.Fatalf("ListenUnix() = %v", err)
	}
	defer listener.Close()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o666 {
		t.Errorf("mode = %v, want %v", info.Mode().Perm(), os.FileMode(0o666))
	}
}

func TestListenUnix_Exists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ListenUnix(path, 0o666); err == nil {
		t.Error("ListenUnix() = nil, want an error, since the path exists")
	}
}
