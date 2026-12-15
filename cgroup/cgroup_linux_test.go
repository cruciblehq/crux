//go:build linux

package cgroup

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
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

func testCgroup(t *testing.T) string {
	t.Helper()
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
	return cg
}

func TestStart(t *testing.T) {
	cg := testCgroup(t)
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

func TestKill(t *testing.T) {
	cg := testCgroup(t)
	below := path.Join(cg, "below")
	if err := Create(below); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("sleep", "600")
	if err := Start(cmd, below); err != nil {
		t.Fatal(err)
	}

	if err := Kill(context.Background(), cg); err != nil {
		t.Fatalf("Kill() = %v, want nil", err)
	}
	if busy, err := populated(cg); err != nil || busy {
		t.Errorf("populated() = %v, %v, want false, nil", busy, err)
	}
	if err := cmd.Wait(); err == nil {
		t.Error("Wait() = nil, want the process killed")
	}
}

func TestWatchEventsReportsEmpty(t *testing.T) {
	cg := testCgroup(t)
	cmd := exec.Command("sleep", "600")
	if err := Start(cmd, cg); err != nil {
		t.Fatal(err)
	}
	empty := make(chan struct{}, 1)
	w, err := watchEvents(cg, empty)
	if err != nil || w == nil {
		t.Fatalf("watchEvents() = %v, %v, want a watcher", w, err)
	}
	defer w.Close()
	if err := checkEmpty(cg, empty); err != nil || len(empty) != 0 {
		t.Fatalf("checkEmpty() = %v with %d sends, want nil with none while the process runs", err, len(empty))
	}

	// Only an event of the kernel can report the exit now, since nothing reads the file again otherwise.
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	<-empty
	_ = cmd.Wait()
}

func TestKillMissing(t *testing.T) {
	if err := Kill(context.Background(), fmt.Sprintf("/cgroup-test-%s", rand.Text())); err != nil {
		t.Errorf("Kill() = %v, want nil", err)
	}
}

func TestStartAfterKillInNewCgroup(t *testing.T) {
	cg := testCgroup(t)
	if err := Kill(context.Background(), cg); err != nil {
		t.Fatal(err)
	}
	if err := Remove(cg); err != nil {
		t.Fatal(err)
	}
	if err := Create(cg); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("true")
	if err := Start(cmd, cg); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Errorf("Wait() = %v, want a process started in the new cgroup to run", err)
	}
}

func TestKillInvalid(t *testing.T) {
	if err := Kill(context.Background(), "worker"); !errors.Is(err, ErrInvalidCgroup) {
		t.Errorf("Kill() = %v, want %v", err, ErrInvalidCgroup)
	}
}
