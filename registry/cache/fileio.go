package cache

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"

	"github.com/cruciblehq/crux/utils/codec"
	"github.com/cruciblehq/crux/utils/crex"
	"github.com/cruciblehq/crux/utils/file"
)

// Opens a file, returning [ErrEntryNotFound] if it doesn't exist.
func openFile(path string) (*os.File, error) {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil, ErrEntryNotFound
	}
	if err != nil {
		return nil, crex.From(crex.Explain(err)).
			Description(descReadEntry).
			Err()
	}
	return f, nil
}

// Reads and parses an entry metadata file.
//
// Returns [ErrEntryNotFound] if the file doesn't exist, and an error wrapping
// [ErrInvalidEntry] if it does not decode.
func readMeta(metaPath string) (*Entry, error) {
	data, err := os.ReadFile(metaPath)
	if os.IsNotExist(err) {
		return nil, ErrEntryNotFound
	}
	if err != nil {
		return nil, crex.From(crex.Explain(err)).
			Description(descReadEntry).
			Err()
	}

	var entry Entry
	if err := codec.Decode(data, &entry, codec.JSON); err != nil {
		return nil, crex.From(err).
			Is(ErrInvalidEntry).
			Description(descReadEntry).
			Reason("the metadata of the entry does not decode").
			Err()
	}
	return &entry, nil
}

// Writes entry as JSON to metaPath atomically.
//
// An entry that does not encode is a defect, since [Entry] always encodes.
func writeMeta(metaPath string, entry *Entry) error {
	data, err := codec.Encode(entry, codec.JSON)
	if err != nil {
		return crex.From(err).
			Description(descWriteEntry).
			Blame(crex.BlameDeveloper).
			Err()
	}
	if err := file.WriteFile(metaPath, data, file.DefaultFileMode); err != nil {
		return crex.From(crex.Explain(err)).
			Description(descWriteEntry).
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
		return nil, "", 0, crex.From(crex.Explain(err)).
			Description(descWriteEntry).
			Err()
	}

	h := sha256.New()
	size, err := io.Copy(io.MultiWriter(a, h), r)
	if err != nil {
		a.Abort()
		return nil, "", 0, crex.From(crex.Explain(err)).
			Description(descWriteEntry).
			Err()
	}
	return a, fmt.Sprintf("sha256:%s", hex.EncodeToString(h.Sum(nil))), size, nil
}
