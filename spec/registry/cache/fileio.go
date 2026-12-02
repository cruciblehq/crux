package cache

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"

	"github.com/cruciblehq/utils-go/codec"
	"github.com/cruciblehq/utils-go/crex"
	"github.com/cruciblehq/utils-go/file"
)

// Opens a file, returning [ErrEntryNotFound] if it doesn't exist.
func openFile(path string) (*os.File, error) {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil, ErrEntryNotFound
	}
	return f, err
}

// Reads and parses an entry metadata file.
//
// Returns [ErrEntryNotFound] if the file doesn't exist.
func readMeta(metaPath string) (*Entry, error) {
	data, err := os.ReadFile(metaPath)
	if os.IsNotExist(err) {
		return nil, ErrEntryNotFound
	}
	if err != nil {
		return nil, crex.SystemError(descCannotReadCache, "failed to read the cache metadata file").
			Recovery(recoveryClearCache).
			Cause(err).
			Err()
	}

	var entry Entry
	if err := codec.Decode(data, &entry, codec.JSON); err != nil {
		return nil, crex.SystemError(descCannotReadCache, "the cache metadata file is corrupt").
			Recovery(recoveryClearCache).
			Cause(err).
			Err()
	}
	return &entry, nil
}

// Writes entry as JSON to metaPath atomically.
func writeMeta(metaPath string, entry *Entry) error {
	data, err := codec.Encode(entry, codec.JSON)
	if err != nil {
		return crex.SystemError(descCannotWriteCache, "failed to encode the cache metadata").
			Recovery(recoveryClearCache).
			Cause(err).
			Err()
	}
	if err := file.WriteFile(metaPath, data, file.DefaultFileMode); err != nil {
		return crex.SystemError(descCannotWriteCache, "failed to write the cache metadata file").
			Recovery(recoveryFreeSpace).
			Cause(err).
			Err()
	}
	return nil
}

// Streams r into a temporary file in dir, and returns the file uncommitted
// with the digest and size of what it read.
//
// The digest is "sha256:" followed by the hex hash. The caller commits or
// aborts the file. Nothing is left behind on error.
func stageArchive(r io.Reader, dir string) (*file.AtomicFile, string, int64, error) {
	a, err := file.CreateAtomic(dir, file.DefaultFileMode)
	if err != nil {
		return nil, "", 0, err
	}

	h := sha256.New()
	size, err := io.Copy(io.MultiWriter(a, h), r)
	if err != nil {
		a.Abort()
		return nil, "", 0, err
	}
	return a, fmt.Sprintf("sha256:%s", hex.EncodeToString(h.Sum(nil))), size, nil
}
