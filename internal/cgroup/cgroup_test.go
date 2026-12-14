package cgroup

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestLayout(t *testing.T) {
	slice := Slice("crux.acme.shop.1.0.0", "web")
	worker := Worker(slice, "api-1", "main")
	if worker != "/crux.acme.shop.1.0.0/web/api-1/main" {
		t.Errorf("Worker() = %q, want %q", worker, "/crux.acme.shop.1.0.0/web/api-1/main")
	}
	if got := Container(worker, "c1"); got != "/crux.acme.shop.1.0.0/web/api-1/main/c1" {
		t.Errorf("Container() = %q, want %q", got, "/crux.acme.shop.1.0.0/web/api-1/main/c1")
	}
	if got := Companion(worker); got != "/crux.acme.shop.1.0.0/web/api-1/main/companion" {
		t.Errorf("Companion() = %q, want %q", got, "/crux.acme.shop.1.0.0/web/api-1/main/companion")
	}
}

func TestInContainer(t *testing.T) {
	tests := []struct {
		cgroup string
		want   bool
	}{
		{"/crux/worker/container", true},
		{"/crux/worker/container/child", true},
		{"/crux/worker", false},
		{"/crux/worker/companion", false},
		{"/crux/worker/companion/child", false},
		{"/crux/workers/container", false},
		{"/crux", false},
	}
	for _, tt := range tests {
		if got := InContainer("/crux/worker", tt.cgroup); got != tt.want {
			t.Errorf("InContainer(%q) = %v, want %v", tt.cgroup, got, tt.want)
		}
	}
}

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
