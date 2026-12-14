package cache

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/cruciblehq/crux/utils/codec"
)

func TestOpenFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file.txt")
	if err := os.WriteFile(path, []byte("data"), 0644); err != nil {
		t.Fatal(err)
	}

	f, err := openFile(path)
	if err != nil {
		t.Fatalf("openFile() = %v, want nil", err)
	}
	f.Close()
}

func TestOpenFile_NotFound(t *testing.T) {
	if _, err := openFile(filepath.Join(t.TempDir(), "missing")); !errors.Is(err, ErrEntryNotFound) {
		t.Errorf("openFile() = %v, want %v", err, ErrEntryNotFound)
	}
}

func TestReadMeta(t *testing.T) {
	path := filepath.Join(t.TempDir(), "meta.json")
	data, err := codec.Encode(Entry{
		Digest:    "sha256:abc",
		Size:      42,
		Reference: "acme/api 1.0.0",
		CreatedAt: 1000,
	}, codec.JSON)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatal(err)
	}

	got, err := readMeta(path)
	if err != nil {
		t.Fatalf("readMeta() = %v, want nil", err)
	}
	if got.Digest != "sha256:abc" || got.Size != 42 || got.Reference != "acme/api 1.0.0" || got.CreatedAt != 1000 {
		t.Errorf("readMeta() = %+v, want the written entry", got)
	}
}

func TestReadMeta_NotFound(t *testing.T) {
	if _, err := readMeta(filepath.Join(t.TempDir(), "missing.json")); !errors.Is(err, ErrEntryNotFound) {
		t.Errorf("readMeta() = %v, want %v", err, ErrEntryNotFound)
	}
}

func TestReadMeta_InvalidJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(path, []byte("{invalid"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := readMeta(path); err == nil {
		t.Error("readMeta() = nil, want an error")
	}
}

func TestWriteMeta(t *testing.T) {
	path := filepath.Join(t.TempDir(), "meta.json")
	entry := &Entry{
		Digest:    "sha256:def",
		Size:      99,
		Reference: "acme/api 2.0.0",
		CreatedAt: 5,
	}

	if err := writeMeta(path, entry); err != nil {
		t.Fatalf("writeMeta() = %v, want nil", err)
	}
	got, err := readMeta(path)
	if err != nil {
		t.Fatal(err)
	}
	if *got != *entry {
		t.Errorf("readMeta() = %+v, want %+v", got, entry)
	}
}

func TestWriteMeta_BadPath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "no", "such", "dir", "meta.json")
	if err := writeMeta(path, &Entry{}); err == nil {
		t.Error("writeMeta() = nil, want an error")
	}
}

func TestStageArchive(t *testing.T) {
	dir := t.TempDir()
	content := "hello world"

	staged, digest, size, err := stageArchive(strings.NewReader(content), dir)
	if err != nil {
		t.Fatalf("stageArchive() = %v, want nil", err)
	}
	if size != int64(len(content)) {
		t.Errorf("size = %d, want %d", size, len(content))
	}
	if want := testDigest(t, []byte(content)); digest != want {
		t.Errorf("digest = %s, want %s", digest, want)
	}

	dest := filepath.Join(dir, "out.bin")
	if err := staged.Commit(dest); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != content {
		t.Errorf("content = %q, want %q", data, content)
	}
}

func TestStageArchive_ReadError(t *testing.T) {
	dir := t.TempDir()

	if _, _, _, err := stageArchive(iotest.ErrReader(os.ErrClosed), dir); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("stageArchive() = %v, want %v", err, os.ErrClosed)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("dir has %d entries after a failed write, want 0", len(entries))
	}
}
