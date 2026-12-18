package containerd

import (
	"errors"
	"testing"

	"github.com/containerd/containerd/v2/core/mount"
)

func TestUpperDir(t *testing.T) {
	mounts := []mount.Mount{{
		Type:    "overlay",
		Source:  "overlay",
		Options: []string{"index=off", "workdir=/s/2/work", "upperdir=/s/2/fs", "lowerdir=/s/1/fs"},
	}}
	dir, err := upperDir(mounts)
	if err != nil {
		t.Fatalf("upperDir() = %v", err)
	}
	if dir != "/s/2/fs" {
		t.Errorf("upperDir() = %q, want %q", dir, "/s/2/fs")
	}
}

func TestUpperDirBindMount(t *testing.T) {
	mounts := []mount.Mount{{
		Type:    "bind",
		Source:  "/s/1/fs",
		Options: []string{"rbind", "rw"},
	}}
	if _, err := upperDir(mounts); !errors.Is(err, ErrContainer) {
		t.Errorf("upperDir() = %v, want %v", err, ErrContainer)
	}
}

func TestUpperDirSeveralMounts(t *testing.T) {
	mounts := []mount.Mount{{Type: "overlay"}, {Type: "overlay"}}
	if _, err := upperDir(mounts); !errors.Is(err, ErrContainer) {
		t.Errorf("upperDir() = %v, want %v", err, ErrContainer)
	}
}
