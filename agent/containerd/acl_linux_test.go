//go:build linux

package containerd

import (
	"context"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/crex"
)

// An access list version 2 with the owner, group 9, the mask, and others.
func groupACL() []byte {
	b := binary.LittleEndian.AppendUint32(nil, 2)
	for _, e := range []struct {
		tag uint16
		id  uint32
	}{{0x01, 0xffffffff}, {0x04, 0xffffffff}, {0x08, 9}, {0x10, 0xffffffff}, {0x20, 0xffffffff}} {
		b = binary.LittleEndian.AppendUint16(b, e.tag)
		b = binary.LittleEndian.AppendUint16(b, 6)
		b = binary.LittleEndian.AppendUint32(b, e.id)
	}
	return b
}

func writeFile(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFindACL(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "etc", "plain"))
	shared := filepath.Join(dir, "srv", "shared")
	writeFile(t, shared)
	if err := unix.Setxattr(shared, "system.posix_acl_access", groupACL(), 0); err != nil {
		if errors.Is(err, unix.ENOTSUP) {
			t.Skip("the file system of the test's temporary directory has no access control lists")
		}
		t.Fatal(err)
	}
	got, err := findACL(dir)
	if err != nil {
		t.Fatalf("findACL() = %v", err)
	}
	if got != "/srv/shared" {
		t.Errorf("findACL() = %q, want %q", got, "/srv/shared")
	}
}

func TestFindACLNone(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "etc", "plain"))
	if err := os.Symlink("plain", filepath.Join(dir, "etc", "link")); err != nil {
		t.Fatal(err)
	}
	got, err := findACL(dir)
	if err != nil || got != "" {
		t.Errorf("findACL() = %q, %v, want none", got, err)
	}
}

func TestFindACLMissingDir(t *testing.T) {
	if _, err := findACL(filepath.Join(t.TempDir(), "missing")); !errors.Is(err, ErrContainer) {
		t.Errorf("findACL() = %v, want %v", err, ErrContainer)
	}
}

func TestRefuseAllACLs(t *testing.T) {
	a := testContainerdAgent(t)
	ctr := testContainer(t, a, map[string]string{"hello": "hi"})
	ctx := context.Background()
	upper, err := ctr.upperDir(ctx)
	if err != nil {
		t.Fatalf("upperDir() = %v", err)
	}
	shared := filepath.Join(upper, "shared")
	writeFile(t, shared)
	if err := unix.Setxattr(shared, "system.posix_acl_access", groupACL(), 0); err != nil {
		t.Fatal(err)
	}
	err = ctr.refuseAllACLs(ctx)
	if !errors.Is(err, agent.ErrUnsupportedFile) {
		t.Errorf("refuseAllACLs() = %v, want %v", err, agent.ErrUnsupportedFile)
	}
	if got := crex.BlameOf(err); got != crex.BlameUser {
		t.Errorf("blame = %q, want %q", got, crex.BlameUser)
	}
}

func TestRefuseAllACLsNone(t *testing.T) {
	a := testContainerdAgent(t)
	ctr := testContainer(t, a, map[string]string{"hello": "hi"})
	if err := ctr.refuseAllACLs(context.Background()); err != nil {
		t.Errorf("refuseAllACLs() = %v, want nil", err)
	}
}
