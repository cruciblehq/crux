package cache

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/cruciblehq/crux/utils/archive"
)

func testArchive(t *testing.T, files map[string]string) []byte {
	t.Helper()
	src := t.TempDir()
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(src, name), []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	var buf bytes.Buffer
	if err := archive.Write(&buf, src, "", archive.Zstd); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func testDigest(t *testing.T, data []byte) string {
	t.Helper()
	h := sha256.Sum256(data)
	return fmt.Sprintf("sha256:%s", hex.EncodeToString(h[:]))
}

func testOpen(t *testing.T) *Cache {
	t.Helper()
	c, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func testPut(t *testing.T, c *Cache, ref string, data []byte) *Entry {
	t.Helper()
	entry, err := c.Put(ref, bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return entry
}

func TestOpen(t *testing.T) {
	dir := t.TempDir()
	c, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, lockFilename)); err != nil {
		t.Errorf("lock file stat = %v, want nil", err)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestOpen_CreatesDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested", "cache")
	c, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	if _, err := os.Stat(dir); err != nil {
		t.Errorf("cache directory stat = %v, want nil", err)
	}
}

func TestCacheClose_Idempotent(t *testing.T) {
	c := testOpen(t)
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if err := c.Close(); err != nil {
		t.Errorf("second Close() = %v, want nil", err)
	}
}

func TestCachePut(t *testing.T) {
	c := testOpen(t)
	data := testArchive(t, map[string]string{"hello.txt": "world"})

	entry := testPut(t, c, "acme/api 1.0.0", data)

	if entry.Digest != testDigest(t, data) {
		t.Errorf("Digest = %q, want %q", entry.Digest, testDigest(t, data))
	}
	if entry.Size != int64(len(data)) {
		t.Errorf("Size = %d, want %d", entry.Size, len(data))
	}
	if entry.Reference != "acme/api 1.0.0" {
		t.Errorf("Reference = %q, want %q", entry.Reference, "acme/api 1.0.0")
	}
	if entry.CreatedAt == 0 {
		t.Error("CreatedAt = 0, want the time of storage")
	}
}

func TestCachePut_Layout(t *testing.T) {
	c := testOpen(t)
	data := []byte("content")
	digest := testDigest(t, data)

	testPut(t, c, "", data)

	hash := digest[len("sha256:"):]
	path := filepath.Join(c.root, archivesDir, "sha256", hash[:2], hash[2:], archiveFilename)
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%q) = %v, want nil", path, err)
	}
	if !bytes.Equal(got, data) {
		t.Errorf("stored archive = %q, want %q", got, data)
	}
}

func TestCacheGet(t *testing.T) {
	c := testOpen(t)
	entry := testPut(t, c, "acme/api 1.0.0", []byte("content"))

	got, err := c.Get(entry.Digest)
	if err != nil {
		t.Fatalf("Get() = %v, want nil", err)
	}
	if *got != *entry {
		t.Errorf("Get() = %+v, want %+v", got, entry)
	}
}

func TestCacheGet_NotFound(t *testing.T) {
	c := testOpen(t)
	if _, err := c.Get(testDigest(t, []byte("absent"))); !errors.Is(err, ErrEntryNotFound) {
		t.Errorf("Get() = %v, want %v", err, ErrEntryNotFound)
	}
}

func TestCachePut_SameContentTwice(t *testing.T) {
	c := testOpen(t)
	data := []byte("content")

	first := testPut(t, c, "acme/api 1.0.0", data)
	second := testPut(t, c, "acme/api 1.0.1", data)

	if second.Digest != first.Digest || second.CreatedAt != first.CreatedAt {
		t.Errorf("second Put() = %+v, want the first entry kept", second)
	}
	if second.Reference != "acme/api 1.0.1" {
		t.Errorf("Reference = %q, want %q", second.Reference, "acme/api 1.0.1")
	}
	entries, err := c.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("List() has %d entries, want 1", len(entries))
	}
}

func TestCachePut_SameContentEmptyReference(t *testing.T) {
	c := testOpen(t)
	data := []byte("content")

	testPut(t, c, "acme/api 1.0.0", data)
	second := testPut(t, c, "", data)

	if second.Reference != "acme/api 1.0.0" {
		t.Errorf("Reference = %q, want %q", second.Reference, "acme/api 1.0.0")
	}
}

func TestCachePutWithDigest(t *testing.T) {
	c := testOpen(t)
	data := []byte("content")

	entry, err := c.PutWithDigest("acme/api 1.0.0", testDigest(t, data), bytes.NewReader(data))
	if err != nil {
		t.Fatalf("PutWithDigest() = %v, want nil", err)
	}
	if entry.Digest != testDigest(t, data) {
		t.Errorf("Digest = %q, want %q", entry.Digest, testDigest(t, data))
	}
}

func TestCachePutWithDigest_Mismatch(t *testing.T) {
	c := testOpen(t)
	data := []byte("content")

	_, err := c.PutWithDigest("acme/api 1.0.0", testDigest(t, []byte("other")), bytes.NewReader(data))
	if !errors.Is(err, ErrInvalidArchive) {
		t.Fatalf("PutWithDigest() = %v, want %v", err, ErrInvalidArchive)
	}
	if has, _ := c.Has(testDigest(t, data)); has {
		t.Error("Has() = true after a mismatch, want false")
	}
	entries, err := os.ReadDir(filepath.Join(c.root, archivesDir))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("archives directory has %d entries after a mismatch, want 0", len(entries))
	}
}

func TestCachePutWithDigest_InvalidDigest(t *testing.T) {
	c := testOpen(t)
	if _, err := c.PutWithDigest("", "sha256:../../x", bytes.NewReader([]byte("content"))); !errors.Is(err, ErrInvalidDigest) {
		t.Errorf("PutWithDigest() = %v, want %v", err, ErrInvalidDigest)
	}
}

func TestCacheHas(t *testing.T) {
	c := testOpen(t)
	entry := testPut(t, c, "", []byte("content"))

	has, err := c.Has(entry.Digest)
	if err != nil || !has {
		t.Errorf("Has() = %v, %v, want true, nil", has, err)
	}
}

func TestCacheHas_Absent(t *testing.T) {
	c := testOpen(t)

	has, err := c.Has(testDigest(t, []byte("absent")))
	if err != nil || has {
		t.Errorf("Has() = %v, %v, want false, nil", has, err)
	}
}

func TestCacheOpenArchive(t *testing.T) {
	c := testOpen(t)
	data := []byte("content")
	entry := testPut(t, c, "", data)

	rc, err := c.OpenArchive(entry.Digest)
	if err != nil {
		t.Fatalf("OpenArchive() = %v, want nil", err)
	}
	got, err := io.ReadAll(rc)
	rc.Close()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, data) {
		t.Errorf("archive = %q, want %q", got, data)
	}
}

func TestCacheOpenArchive_NotFound(t *testing.T) {
	c := testOpen(t)
	if _, err := c.OpenArchive(testDigest(t, []byte("absent"))); !errors.Is(err, ErrEntryNotFound) {
		t.Errorf("OpenArchive() = %v, want %v", err, ErrEntryNotFound)
	}
}

func TestCacheExtract(t *testing.T) {
	c := testOpen(t)
	entry := testPut(t, c, "", testArchive(t, map[string]string{"hello.txt": "world"}))

	dir, err := c.Extract(entry.Digest)
	if err != nil {
		t.Fatalf("Extract() = %v, want nil", err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "hello.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "world" {
		t.Errorf("hello.txt = %q, want %q", got, "world")
	}
}

func TestCacheExtract_Once(t *testing.T) {
	c := testOpen(t)
	entry := testPut(t, c, "", testArchive(t, map[string]string{"hello.txt": "world"}))

	first, err := c.Extract(entry.Digest)
	if err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(first, "marker")
	if err := os.WriteFile(marker, nil, 0644); err != nil {
		t.Fatal(err)
	}

	second, err := c.Extract(entry.Digest)
	if err != nil {
		t.Fatalf("second Extract() = %v, want nil", err)
	}
	if second != first {
		t.Errorf("second Extract() = %q, want %q", second, first)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Errorf("marker stat = %v, want nil since the archive is extracted only once", err)
	}
}

func TestCacheExtract_NotFound(t *testing.T) {
	c := testOpen(t)
	if _, err := c.Extract(testDigest(t, []byte("absent"))); !errors.Is(err, ErrEntryNotFound) {
		t.Errorf("Extract() = %v, want %v", err, ErrEntryNotFound)
	}
}

func TestCacheDelete(t *testing.T) {
	c := testOpen(t)
	entry := testPut(t, c, "", testArchive(t, map[string]string{"hello.txt": "world"}))
	dir, err := c.Extract(entry.Digest)
	if err != nil {
		t.Fatal(err)
	}

	if err := c.Delete(entry.Digest); err != nil {
		t.Fatalf("Delete() = %v, want nil", err)
	}
	if has, _ := c.Has(entry.Digest); has {
		t.Error("Has() = true after Delete, want false")
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("extracted directory stat = %v, want not exist", err)
	}
}

func TestCacheExtract_RecordsUse(t *testing.T) {
	c := testOpen(t)
	entry := testPut(t, c, "", testArchive(t, map[string]string{"hello.txt": "world"}))
	if entry.UsedAt != entry.CreatedAt {
		t.Errorf("UsedAt = %d after Put, want %d", entry.UsedAt, entry.CreatedAt)
	}
	dir, _, err := c.entryPaths(entry.Digest)
	if err != nil {
		t.Fatal(err)
	}
	entry.UsedAt = 1
	if err := writeMeta(filepath.Join(dir, metaFilename), entry); err != nil {
		t.Fatal(err)
	}

	if _, err := c.Extract(entry.Digest); err != nil {
		t.Fatal(err)
	}

	got, err := c.Get(entry.Digest)
	if err != nil {
		t.Fatal(err)
	}
	if got.UsedAt <= 1 {
		t.Errorf("UsedAt = %d after Extract, want the time of the extraction", got.UsedAt)
	}
}

func TestCacheDeleteArchive(t *testing.T) {
	c := testOpen(t)
	entry := testPut(t, c, "", testArchive(t, map[string]string{"hello.txt": "world"}))
	if _, err := c.Extract(entry.Digest); err != nil {
		t.Fatal(err)
	}

	if err := c.DeleteArchive(entry.Digest); err != nil {
		t.Fatalf("DeleteArchive() = %v, want nil", err)
	}
	if _, err := c.OpenArchive(entry.Digest); !errors.Is(err, ErrEntryNotFound) {
		t.Errorf("OpenArchive() = %v, want %v", err, ErrEntryNotFound)
	}
	dir, err := c.Extract(entry.Digest)
	if err != nil {
		t.Fatalf("Extract() = %v, want nil", err)
	}
	if data, err := os.ReadFile(filepath.Join(dir, "hello.txt")); err != nil || string(data) != "world" {
		t.Errorf("hello.txt = %q, %v, want %q", data, err, "world")
	}
}

func TestCacheDeleteArchive_NotExtracted(t *testing.T) {
	c := testOpen(t)
	entry := testPut(t, c, "", testArchive(t, map[string]string{"hello.txt": "world"}))

	if err := c.DeleteArchive(entry.Digest); !errors.Is(err, ErrNotExtracted) {
		t.Errorf("DeleteArchive() = %v, want %v", err, ErrNotExtracted)
	}
}

func TestCacheDeleteArchive_NotFound(t *testing.T) {
	c := testOpen(t)
	if err := c.DeleteArchive(testDigest(t, []byte("absent"))); !errors.Is(err, ErrEntryNotFound) {
		t.Errorf("DeleteArchive() = %v, want %v", err, ErrEntryNotFound)
	}
}

func TestCacheDelete_NotFound(t *testing.T) {
	c := testOpen(t)
	if err := c.Delete(testDigest(t, []byte("absent"))); !errors.Is(err, ErrEntryNotFound) {
		t.Errorf("Delete() = %v, want %v", err, ErrEntryNotFound)
	}
}

func TestCacheList(t *testing.T) {
	c := testOpen(t)
	a := testPut(t, c, "acme/a 1.0.0", []byte("a"))
	b := testPut(t, c, "acme/b 1.0.0", []byte("b"))

	entries, err := c.List()
	if err != nil {
		t.Fatalf("List() = %v, want nil", err)
	}
	if len(entries) != 2 {
		t.Fatalf("List() has %d entries, want 2", len(entries))
	}
	found := map[string]bool{}
	for _, e := range entries {
		found[e.Digest] = true
	}
	if !found[a.Digest] || !found[b.Digest] {
		t.Errorf("List() = %+v, want %q and %q", entries, a.Digest, b.Digest)
	}
}

func TestCacheList_Empty(t *testing.T) {
	c := testOpen(t)
	entries, err := c.List()
	if err != nil || len(entries) != 0 {
		t.Errorf("List() = %v, %v, want no entries, nil", entries, err)
	}
}

func TestCacheClear(t *testing.T) {
	c := testOpen(t)
	entry := testPut(t, c, "", testArchive(t, map[string]string{"hello.txt": "world"}))
	if _, err := c.Extract(entry.Digest); err != nil {
		t.Fatal(err)
	}

	if err := c.Clear(); err != nil {
		t.Fatalf("Clear() = %v, want nil", err)
	}
	if has, _ := c.Has(entry.Digest); has {
		t.Error("Has() = true after Clear, want false")
	}
	if _, err := os.Stat(filepath.Join(c.root, extractedDir)); !os.IsNotExist(err) {
		t.Errorf("extracted tree stat = %v, want not exist", err)
	}
}

func TestInvalidDigest(t *testing.T) {
	c := testOpen(t)
	for _, digest := range []string{"", "sha256", "sha256:", ":abc", "sha256:../../x", "SHA256:AB", "sha256:ABC", "sha256:zz", "sha256:ab", " sha256:abc", "sha-256:abc", "sha256:ab/cd"} {
		if _, err := c.Has(digest); !errors.Is(err, ErrInvalidDigest) {
			t.Errorf("Has(%q) = %v, want %v", digest, err, ErrInvalidDigest)
		}
	}
}
