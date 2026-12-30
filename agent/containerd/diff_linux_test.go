//go:build linux

package containerd

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/containerd/containerd/v2/core/mount"
	"github.com/opencontainers/go-digest"
	"golang.org/x/sys/unix"

	"github.com/cruciblehq/crux/archive"
)

func entries(t *testing.T, data []byte) map[string]*tar.Header {
	t.Helper()
	headers := make(map[string]*tar.Header)
	tr := tar.NewReader(bytes.NewReader(data))
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return headers
		}
		if err != nil {
			t.Fatal(err)
		}
		headers[hdr.Name] = hdr
	}
}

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

func changedDirs(t *testing.T) (string, string) {
	t.Helper()
	base, upper := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(base, "etc", "kept"))
	writeFile(t, filepath.Join(base, "etc", "changed"))
	writeFile(t, filepath.Join(upper, "etc", "changed"))
	writeFile(t, filepath.Join(upper, "etc", "added"))
	return base, upper
}

func TestWriteAllChanges(t *testing.T) {
	base, upper := changedDirs(t)
	var out bytes.Buffer
	if err := writeAllChanges(context.Background(), &out, base, upper); err != nil {
		t.Fatalf("writeAllChanges() = %v", err)
	}
	got := entries(t, out.Bytes())
	for _, name := range []string{"etc/changed", "etc/added"} {
		if got[name] == nil {
			t.Errorf("entry %q missing, have %v", name, got)
		}
	}
	if got["etc/kept"] != nil {
		t.Error("entry etc/kept is in the layer, want only changes")
	}
}

func TestWriteAllChangesWhiteout(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("creating an overlay whiteout takes root")
	}
	base, upper := changedDirs(t)
	if err := unix.Mknod(filepath.Join(upper, "etc", "kept"), unix.S_IFCHR, 0); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := writeAllChanges(context.Background(), &out, base, upper); err != nil {
		t.Fatalf("writeAllChanges() = %v", err)
	}
	if got := entries(t, out.Bytes()); got["etc/.wh.kept"] == nil {
		t.Errorf("entry etc/.wh.kept missing, have %v", got)
	}
}

// A block that holds the user and group IDs of the test's files.
func testBlock() idBlock {
	return idBlock(min(os.Getuid(), os.Getgid()))
}

func TestShiftAllChanges(t *testing.T) {
	base, upper := changedDirs(t)
	var out bytes.Buffer
	if err := shiftAllChanges(context.Background(), &out, base, upper, testBlock()); err != nil {
		t.Fatalf("shiftAllChanges() = %v", err)
	}
	hdr := entries(t, out.Bytes())["etc/added"]
	wantUID, wantGID := os.Getuid()-int(testBlock()), os.Getgid()-int(testBlock())
	if hdr == nil || hdr.Uid != wantUID || hdr.Gid != wantGID {
		t.Errorf("etc/added = %+v, want owned by %d:%d", hdr, wantUID, wantGID)
	}
}

func TestShiftAllChangesOwnerOutsideBlock(t *testing.T) {
	base, upper := changedDirs(t)
	err := shiftAllChanges(context.Background(), io.Discard, base, upper, testBlock()+1)
	if !errors.Is(err, archive.ErrInvalidArchive) {
		t.Errorf("shiftAllChanges() = %v, want %v", err, archive.ErrInvalidArchive)
	}
}

func TestCompressLayer(t *testing.T) {
	var compressed bytes.Buffer
	digester := digest.SHA256.Digester()
	err := compressLayer(&compressed, digester.Hash(), func(w io.Writer) error {
		_, err := w.Write([]byte("layer"))
		return err
	})
	if err != nil {
		t.Fatalf("compressLayer() = %v", err)
	}
	if digester.Digest() != digest.FromString("layer") {
		t.Errorf("uncompressed digest = %s, want %s", digester.Digest(), digest.FromString("layer"))
	}
	gz, err := gzip.NewReader(&compressed)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(gz)
	if err != nil || string(data) != "layer" {
		t.Errorf("decompressed = %q, %v, want %q", data, err, "layer")
	}
}
