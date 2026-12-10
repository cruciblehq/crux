package cache

import (
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"sync"
	"time"

	"github.com/cruciblehq/crux/spec/reference"
	"github.com/cruciblehq/crux/utils/archive"
	"github.com/cruciblehq/crux/utils/crex"
	"github.com/cruciblehq/crux/utils/file"
	"github.com/cruciblehq/crux/utils/iox"
)

// Descriptions of failures of the cache.
const (
	descOpenCache   = "cannot open cache"
	descReadEntry   = "cannot read cache entry"
	descWriteEntry  = "cannot write cache entry"
	descDeleteEntry = "cannot delete cache entry"
)

const (
	lockFilename    = "cache.lock"      // Lock file within the cache root.
	archivesDir     = "archives"        // Tree of stored archives within the cache root.
	extractedDir    = "extracted"       // Tree of extracted archives within the cache root.
	metaFilename    = "meta.json"       // Metadata file within each entry directory.
	archiveFilename = "archive.tar.zst" // Archive file within each entry directory.

	// Fewest characters in a digest hash, so the hash splits into a two
	// character directory and the rest.
	minHashLength = 3
)

// Local cache of package archives, keyed by digest.
//
// Each archive is stored under its digest, so identical content is stored
// once. Operations are protected by a mutex within the process and by a file
// lock across processes. The cache must be closed when no longer needed to
// release the file lock.
type Cache struct {
	root string       // Cache root directory.
	lock *os.File     // File lock handle.
	mu   sync.RWMutex // Mutex for synchronization within the process.
}

// Opens the cache at root, creating it if necessary.
//
// An exclusive file lock is held until Close, so only one process uses the
// cache at a time. Blocks until the lock is available. The caller must call
// Close when done with the cache.
func Open(root string) (*Cache, error) {
	if err := os.MkdirAll(root, file.DefaultDirMode); err != nil {
		return nil, crex.From(crex.Explain(err)).
			Description(descOpenCache).
			Err()
	}

	lockPath := filepath.Join(root, lockFilename)
	lf, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, file.DefaultFileMode)
	if err != nil {
		return nil, crex.From(crex.Explain(err)).
			Description(descOpenCache).
			Err()
	}

	if err := file.Lock(lf); err != nil {
		lf.Close()
		return nil, crex.From(crex.Explain(err)).
			Description(descOpenCache).
			Reason("the cache could not be locked").
			Err()
	}

	return &Cache{
		root: root,
		lock: lf,
	}, nil
}

// Closes the cache and releases the file lock.
//
// If the cache is already closed, this is a no-op. After closing, the cache
// must not be used for any operations.
func (c *Cache) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.lock != nil {
		err := errors.Join(
			file.Unlock(c.lock),
			c.lock.Close(),
		)
		c.lock = nil
		return crex.From(err).
			Description("cannot close cache").
			Err()
	}
	return nil
}

// Whether the cache holds the archive with digest.
func (c *Cache) Has(digest string) (bool, error) {
	dir, _, err := c.entryPaths(digest)
	if err != nil {
		return false, err
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	exists, err := file.PathExists(filepath.Join(dir, metaFilename))
	if err != nil {
		return false, crex.From(crex.Explain(err)).
			Description(descReadEntry).
			Err()
	}
	return exists, nil
}

// Gets the entry of the archive with digest.
//
// Returns [ErrEntryNotFound] if the cache does not hold it.
func (c *Cache) Get(digest string) (*Entry, error) {
	dir, _, err := c.entryPaths(digest)
	if err != nil {
		return nil, err
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return readMeta(filepath.Join(dir, metaFilename))
}

// Opens a reader for the archive with digest.
//
// The caller is responsible for closing the returned reader. The cache's read
// lock is held until the reader is closed, preventing concurrent writes from
// modifying the archive during the read. Returns [ErrEntryNotFound] if the
// cache does not hold the archive.
func (c *Cache) OpenArchive(digest string) (io.ReadCloser, error) {
	dir, _, err := c.entryPaths(digest)
	if err != nil {
		return nil, err
	}
	c.mu.RLock()

	f, err := openFile(filepath.Join(dir, archiveFilename))
	if err != nil {
		c.mu.RUnlock()
		return nil, err
	}
	return iox.NewReadCloser(f, func() error {
		defer c.mu.RUnlock()
		return f.Close()
	}), nil
}

// Extracts the archive with digest and returns the directory holding its
// contents.
//
// The archive is extracted on the first call, atomically, and later calls
// return the same directory. Every call marks the entry as used now
// ([Entry.UsedAt]). The archive is assumed to be a tar archive compressed with
// Zstandard (tar.zst). Returns [ErrEntryNotFound] if the cache does not hold
// the archive.
func (c *Cache) Extract(digest string) (string, error) {
	dir, dest, err := c.entryPaths(digest)
	if err != nil {
		return "", err
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	metaPath := filepath.Join(dir, metaFilename)
	entry, err := readMeta(metaPath)
	if err != nil {
		return "", err
	}

	exists, err := file.PathExists(dest)
	if err != nil {
		return "", crex.From(crex.Explain(err)).
			Description(descReadEntry).
			Err()
	}
	if !exists {
		if err := extractArchive(filepath.Join(dir, archiveFilename), dest); err != nil {
			return "", crex.From(err).
				Description("cannot extract cache entry").
				Err()
		}
	}

	entry.UsedAt = time.Now().Unix()
	if err := writeMeta(metaPath, entry); err != nil {
		return "", err
	}
	return dest, nil
}

// Extracts the archive at path into dest.
//
// Returns [ErrEntryNotFound] if there is no archive at path.
func extractArchive(path, dest string) error {
	f, err := openFile(path)
	if err != nil {
		return err
	}
	defer f.Close()

	return archive.Extract(f, dest, archive.Zstd)
}

// Deletes the archive of the entry with digest, keeping its metadata and its
// extracted contents.
//
// The entry then takes about half the space, and [Cache.Extract] still returns
// its contents, but [Cache.OpenArchive] no longer finds it. Returns an error
// wrapping [ErrEntryNotFound] when the cache does not hold digest, and
// [ErrNotExtracted] when the entry was never extracted, since its archive is
// then its only copy.
func (c *Cache) DeleteArchive(digest string) error {
	dir, extracted, err := c.entryPaths(digest)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	if _, err := readMeta(filepath.Join(dir, metaFilename)); err != nil {
		if errors.Is(err, ErrEntryNotFound) {
			return crex.Newf(ErrEntryNotFound, "the cache holds no archive with digest %q", digest)
		}
		return err
	}
	exists, err := file.PathExists(extracted)
	if err != nil {
		return crex.From(crex.Explain(err)).
			Description(descDeleteEntry).
			Err()
	}
	if !exists {
		return crex.Newf(ErrNotExtracted, "the archive with digest %q was never extracted", digest)
	}

	if err := os.Remove(filepath.Join(dir, archiveFilename)); err != nil && !os.IsNotExist(err) {
		return crex.From(crex.Explain(err)).
			Description(descDeleteEntry).
			Err()
	}
	return nil
}

// Puts archive into the cache under its digest, computed while writing.
//
// ref is the reference the archive is stored for, and may be empty. When the
// cache already holds the digest, the stored archive is kept, since its
// content is identical, and its reference becomes ref when ref is not empty.
func (c *Cache) Put(ref string, archive io.Reader) (*Entry, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.put(ref, "", archive)
}

// Puts archive like [Cache.Put], and checks that its digest is
// expectedDigest.
//
// Returns an error wrapping [ErrInvalidArchive] when the digests differ, and
// then nothing is kept.
func (c *Cache) PutWithDigest(ref, expectedDigest string, archive io.Reader) (*Entry, error) {
	if _, err := digestPath(expectedDigest); err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.put(ref, expectedDigest, archive)
}

// Deletes the archive with digest, its metadata, and its extracted contents.
//
// Returns an error wrapping [ErrEntryNotFound] when the cache does not hold
// digest, and [ErrInvalidDigest] when digest is not valid. Directories left
// empty are removed on a best effort basis.
func (c *Cache) Delete(digest string) error {
	dir, extracted, err := c.entryPaths(digest)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	exists, err := file.PathExists(filepath.Join(dir, metaFilename))
	if err != nil {
		return crex.From(crex.Explain(err)).
			Description(descDeleteEntry).
			Err()
	}
	if !exists {
		return crex.Newf(ErrEntryNotFound, "the cache holds no archive with digest %q", digest)
	}

	err = errors.Join(
		os.RemoveAll(dir),
		os.RemoveAll(extracted),
	)
	c.removeEmptyParents(dir, extracted)
	return crex.From(crex.Explain(err)).
		Description(descDeleteEntry).
		Err()
}

// Removes the directories above dir and extracted, the directories of a
// deleted entry, that the deletion left empty.
//
// A directory that cannot be removed is logged at debug level, since an empty
// directory does no harm.
func (c *Cache) removeEmptyParents(dir, extracted string) {
	for _, pair := range [][2]string{
		{filepath.Dir(dir), c.archivesRoot()},
		{filepath.Dir(extracted), c.extractedRoot()},
	} {
		if err := file.RemoveEmptyParents(pair[0], pair[1]); err != nil {
			slog.Debug("empty cache directory was not removed",
				"dir", pair[0],
				"error", err,
			)
		}
	}
}

// Returns the entries of all stored archives.
//
// Entries whose metadata cannot be read are skipped.
func (c *Cache) List() ([]*Entry, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	root := c.archivesRoot()
	metas, err := fs.Glob(os.DirFS(root), path.Join("*", "*", "*", metaFilename))
	if err != nil {
		return nil, crex.From(err).
			Description("cannot list cache entries").
			Err()
	}

	var entries []*Entry
	for _, m := range metas {
		entry, err := readMeta(filepath.Join(root, filepath.FromSlash(m)))
		if err != nil {
			slog.Debug("cache entry skipped",
				"path", m,
				"error", err,
			)
			continue
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

// Clears the cache, deleting all entries and their extracted contents.
func (c *Cache) Clear() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	err := errors.Join(
		os.RemoveAll(c.archivesRoot()),
		os.RemoveAll(c.extractedRoot()),
	)
	return crex.From(crex.Explain(err)).
		Description("cannot clear cache").
		Err()
}

// Returns the archives root directory path.
func (c *Cache) archivesRoot() string {
	return filepath.Join(c.root, archivesDir)
}

// Returns the extracted root directory path.
func (c *Cache) extractedRoot() string {
	return filepath.Join(c.root, extractedDir)
}

// Returns the directory that stores the archive with digest, and the
// directory it is extracted into.
//
// Returns an error wrapping [ErrInvalidDigest] when digest is not safe to use
// in a path, as [digestPath] checks.
func (c *Cache) entryPaths(digest string) (string, string, error) {
	rel, err := digestPath(digest)
	if err != nil {
		return "", "", err
	}
	return filepath.Join(c.archivesRoot(), rel), filepath.Join(c.extractedRoot(), rel), nil
}

// Puts archive under its digest, with ref as the reference of its entry.
//
// When expectedDigest is not empty and the archive has another digest,
// nothing is kept. The caller holds the write lock.
func (c *Cache) put(ref, expectedDigest string, r io.Reader) (*Entry, error) {
	root := c.archivesRoot()
	if err := os.MkdirAll(root, file.DefaultDirMode); err != nil {
		return nil, crex.From(crex.Explain(err)).
			Description(descWriteEntry).
			Err()
	}

	staged, digest, size, err := stageArchive(r, root)
	if err != nil {
		return nil, err
	}
	defer staged.Abort()

	if expectedDigest != "" && digest != expectedDigest {
		return nil, crex.Newf(ErrInvalidArchive, "archive has digest %q where %q is expected", digest, expectedDigest)
	}

	dir, _, err := c.entryPaths(digest)
	if err != nil {
		return nil, err
	}
	existing, err := readMeta(filepath.Join(dir, metaFilename))
	if err == nil {
		if err := setReference(dir, existing, ref); err != nil {
			return nil, err
		}
		return existing, nil
	}
	if !errors.Is(err, ErrEntryNotFound) {
		return nil, err
	}
	return addEntry(dir, staged, digest, size, ref)
}

// Sets the reference of entry, whose entry directory is dir, to ref, unless
// ref is empty or is the reference of entry already.
func setReference(dir string, entry *Entry, ref string) error {
	if ref == "" || ref == entry.Reference {
		return nil
	}
	entry.Reference = ref
	return writeMeta(filepath.Join(dir, metaFilename), entry)
}

// Moves staged, the archive with digest and size, into the entry directory
// dir, and writes the metadata of the new entry, with ref as its reference.
func addEntry(dir string, staged *file.AtomicFile, digest string, size int64, ref string) (*Entry, error) {
	if err := os.MkdirAll(dir, file.DefaultDirMode); err != nil {
		return nil, crex.From(crex.Explain(err)).
			Description(descWriteEntry).
			Err()
	}
	if err := staged.Commit(filepath.Join(dir, archiveFilename)); err != nil {
		return nil, crex.From(crex.Explain(err)).
			Description(descWriteEntry).
			Err()
	}
	now := time.Now().Unix()
	entry := &Entry{
		Digest:    digest,
		Size:      size,
		Reference: ref,
		CreatedAt: now,
		UsedAt:    now,
	}
	if err := writeMeta(filepath.Join(dir, metaFilename), entry); err != nil {
		return nil, err
	}
	return entry, nil
}

// Returns the path of digest within the archives and extracted trees: the
// algorithm, the first two characters of the hash, and the rest of the hash.
//
// The digest must parse with [reference.ParseDigest], be written as the
// parsed digest is, and have a hash of at least [minHashLength] characters.
// Otherwise returns an error wrapping [ErrInvalidDigest].
func digestPath(digest string) (string, error) {
	d, err := reference.ParseDigest(digest)
	if err != nil {
		return "", crex.Wrap(ErrInvalidDigest, err)
	}
	if d.String() != digest || len(d.Hash) < minHashLength {
		return "", crex.Newf(ErrInvalidDigest, "digest %q must be lowercase, with a hash of at least %d characters", digest, minHashLength)
	}
	return filepath.Join(d.Algorithm, d.Hash[:2], d.Hash[2:]), nil
}
