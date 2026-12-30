//go:build linux

package containerd

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/cruciblehq/crux/archive"
)

func ownedFileArchive(t *testing.T, name string, uid int) *bytes.Reader {
	t.Helper()
	var out bytes.Buffer
	tw := tar.NewWriter(&out)
	err := tw.WriteHeader(&tar.Header{
		Name: name,
		Mode: 0o644,
		Uid:  uid,
		Gid:  uid,
		Size: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return bytes.NewReader(out.Bytes())
}

func TestImportContainerFiles(t *testing.T) {
	a := testContainerdAgent(t)
	ctr := testContainer(t, a, map[string]string{"hello": "hi"})
	ctx := context.Background()
	if err := a.ImportContainerFiles(ctx, ctr.id, ownedFileArchive(t, "imported", 7)); err != nil {
		t.Fatalf("ImportContainerFiles() = %v", err)
	}
	upper, err := ctr.upperDir(ctx)
	if err != nil {
		t.Fatalf("upperDir() = %v", err)
	}
	info, err := os.Lstat(filepath.Join(upper, "imported"))
	if err != nil {
		t.Fatalf("Lstat() = %v, want the imported file", err)
	}
	// User 7 of the container is the block's eighth ID on the instance.
	if st := info.Sys().(*syscall.Stat_t); st.Uid != firstID+7 || st.Gid != firstID+7 {
		t.Errorf("owner = %d:%d, want %d:%d", st.Uid, st.Gid, firstID+7, firstID+7)
	}
}

func TestImportContainerFilesUnmappedID(t *testing.T) {
	a := testContainerdAgent(t)
	ctr := testContainer(t, a, map[string]string{"hello": "hi"})
	err := a.ImportContainerFiles(context.Background(), ctr.id, ownedFileArchive(t, "imported", mappedIDs))
	if !errors.Is(err, archive.ErrInvalidArchive) {
		t.Errorf("ImportContainerFiles() = %v, want %v", err, archive.ErrInvalidArchive)
	}
}
