//go:build linux

package cgroup

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRemoveDirRemovesNestedDirectories(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "blueprint")
	if err := os.MkdirAll(filepath.Join(dir, "s1", "worker"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := removeDir(dir); err != nil {
		t.Fatalf("removeDir() = %v", err)
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Stat() = %v, want %v", err, os.ErrNotExist)
	}
}

func TestRemoveDirMissing(t *testing.T) {
	if err := removeDir(filepath.Join(t.TempDir(), "missing")); err != nil {
		t.Errorf("removeDir() = %v, want nil", err)
	}
}

func TestCreateInvalid(t *testing.T) {
	if err := Create("/a/../../etc"); !errors.Is(err, ErrInvalidCgroup) {
		t.Errorf("Create() = %v, want %v", err, ErrInvalidCgroup)
	}
}

func TestRemoveRoot(t *testing.T) {
	if err := Remove("/"); !errors.Is(err, ErrInvalidCgroup) {
		t.Errorf("Remove() = %v, want %v", err, ErrInvalidCgroup)
	}
}

func TestStartInvalid(t *testing.T) {
	if err := Start(exec.Command("true"), "worker"); !errors.Is(err, ErrInvalidCgroup) {
		t.Errorf("Start() = %v, want %v", err, ErrInvalidCgroup)
	}
}

func TestStart(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("creating a cgroup takes root")
	}
	if _, err := os.Stat(filepath.Join(Root, "cgroup.controllers")); err != nil {
		t.Skip("no cgroup v2 hierarchy is mounted")
	}
	cg := fmt.Sprintf("/cgroup-test-%s", rand.Text())
	if err := Create(cg); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := Remove(cg); err != nil {
			t.Error(err)
		}
	})
	var out bytes.Buffer
	cmd := exec.Command("cat", "/proc/self/cgroup")
	cmd.Stdout = &out
	if err := Start(cmd, cg); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	if got, want := strings.TrimSpace(out.String()), fmt.Sprintf("0::%s", cg); got != want {
		t.Errorf("cgroup = %q, want %q", got, want)
	}
}
