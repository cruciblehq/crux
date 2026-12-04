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

	"github.com/cruciblehq/spec/reference"
	"github.com/cruciblehq/utils-go/archive"
	"github.com/cruciblehq/utils-go/crex"
	"github.com/cruciblehq/utils-go/file"
	"github.com/cruciblehq/utils-go/iox"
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

const (
	descCannotReadCache  = "cannot read cache"
	descCannotWriteCache = "cannot write to cache"
	recoveryClearCache   = "Clear the cache and try again."
	recoveryFreeSpace    = "Free up disk space, then try again."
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
	const description = "cannot open cache"

	if err := os.MkdirAll(root, file.DefaultDirMode); err != nil {
		return nil, crex.SystemError(description, "failed to create the cache directory").
			Recoveryf("Make sure you have write access to %q, then try again.", root).
			Cause(err).
			Err()
	}

	lockPath := filepath.Join(root, lockFilename)
	lf, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, file.DefaultFileMode)
	if err != nil {
		return nil, crex.SystemError(description, "failed to create the cache lock file").
			Recoveryf("Make sure you have write access to %q, then try again.", root).
			Cause(err).
			Err()
	}

	if err := file.Lock(lf); err != nil {
		lf.Close()
		return nil, crex.SystemError(description, "failed to acquire the cache lock").
			Recoveryf("Another process may be holding the lock at %q; wait for it to finish and try again.", lockPath).
			Cause(err).
			Err()
	}

	return &Cache{root: root, lock: lf}, nil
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
		return err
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
	return file.PathExists(filepath.Join(dir, metaFilename))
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
// return the same directory. Every call records the entry as used now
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
		return "", crex.SystemError(descCannotReadCache, "failed to check the extracted cache entry").
			Recovery(recoveryClearCache).
			Cause(err).
			Err()
	}
	if !exists {
		if err := extractArchive(filepath.Join(dir, archiveFilename), dest); err != nil {
			return "", err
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

	if err := archive.Extract(f, dest, archive.Zstd); err != nil {
		return crex.SystemError("cannot extract cache entry", "failed to extract the cached archive").
			Recovery("The cache may be corrupt. Clear the cache and try again.").
			Cause(err).
			Err()
	}
	return nil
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
		return crex.SystemError(descCannotReadCache, "failed to check the extracted cache entry").
			Recovery(recoveryClearCache).
			Cause(err).
			Err()
	}
	if !exists {
		return crex.Newf(ErrNotExtracted, "the archive with digest %q was never extracted", digest)
	}

	if err := os.Remove(filepath.Join(dir, archiveFilename)); err != nil && !os.IsNotExist(err) {
		return crex.SystemError("cannot delete cache entry", "failed to remove the cached archive").
			Recoveryf("Make sure you can modify %s, then try again.", c.root).
			Cause(err).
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
		return crex.SystemError(descCannotReadCache, "failed to check the cache entry").
			Recovery(recoveryClearCache).
			Cause(err).
			Err()
	}
	if !exists {
		return crex.Newf(ErrEntryNotFound, "the cache holds no archive with digest %q", digest)
	}

	err = errors.Join(
		os.RemoveAll(dir),
		os.RemoveAll(extracted),
	)
	if err != nil {
		err = crex.SystemError("cannot delete cache entry", "failed to remove cached files").
			Recoveryf("Make sure you can modify %s, then try again.", c.root).
			Cause(err).
			Err()
	}

	// Best effort removal of the directories left empty.
	for _, pair := range [][2]string{
		{filepath.Dir(dir), c.archivesRoot()},
		{filepath.Dir(extracted), c.extractedRoot()},
	} {
		if pErr := file.RemoveEmptyParents(pair[0], pair[1]); pErr != nil {
			slog.Error("failed to remove empty directory", "dir", pair[0], "error", pErr)
		}
	}

	return err
}

// Returns the entries of all stored archives.
//
// Entries whose metadata cannot be read are logged and skipped.
func (c *Cache) List() ([]*Entry, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	root := c.archivesRoot()
	metas, err := fs.Glob(os.DirFS(root), path.Join("*", "*", "*", metaFilename))
	if err != nil {
		return nil, err
	}

	var entries []*Entry
	for _, m := range metas {
		entry, err := readMeta(filepath.Join(root, filepath.FromSlash(m)))
		if err != nil {
			slog.Error("failed to read cache metadata", "path", m, "error", err)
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

	if err := errors.Join(
		os.RemoveAll(c.archivesRoot()),
		os.RemoveAll(c.extractedRoot()),
	); err != nil {
		return crex.SystemError("cannot clear cache", "failed to remove cached files").
			Recoveryf("Make sure you can write to %s, then try again.", c.root).
			Cause(err).
			Err()
	}
	return nil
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

// Puts archive under its digest and records ref.
//
// When expectedDigest is not empty and the archive has another digest,
// nothing is kept. The caller holds the write lock.
func (c *Cache) put(ref, expectedDigest string, r io.Reader) (*Entry, error) {
	root := c.archivesRoot()
	if err := os.MkdirAll(root, file.DefaultDirMode); err != nil {
		return nil, crex.SystemError(descCannotWriteCache, "failed to create the archives directory").
			Recoveryf("Make sure you have write access to %s, then try again.", root).
			Cause(err).
			Err()
	}

	staged, digest, size, err := stageArchive(r, root)
	if err != nil {
		return nil, crex.SystemError(descCannotWriteCache, "failed to write the cached archive").
			Recovery(recoveryFreeSpace).
			Cause(err).
			Err()
	}
	defer staged.Abort()

	if expectedDigest != "" && digest != expectedDigest {
		return nil, crex.Newf(ErrInvalidArchive, "archive has digest %q where %q is expected", digest, expectedDigest)
	}

	dir, _, err := c.entryPaths(digest)
	if err != nil {
		return nil, err
	}
	metaPath := filepath.Join(dir, metaFilename)

	existing, err := readMeta(metaPath)
	if err == nil {
		if ref == "" || ref == existing.Reference {
			return existing, nil
		}
		existing.Reference = ref
		if err := writeMeta(metaPath, existing); err != nil {
			return nil, err
		}
		return existing, nil
	}
	if !errors.Is(err, ErrEntryNotFound) {
		return nil, err
	}

	if err := os.MkdirAll(dir, file.DefaultDirMode); err != nil {
		return nil, crex.SystemError(descCannotWriteCache, "failed to create the cache entry directory").
			Recoveryf("Make sure you have write access to %s and enough free disk space, then try again.", dir).
			Cause(err).
			Err()
	}
	if err := staged.Commit(filepath.Join(dir, archiveFilename)); err != nil {
		return nil, crex.SystemError(descCannotWriteCache, "failed to write the cached archive").
			Recovery(recoveryFreeSpace).
			Cause(err).
			Err()
	}

	entry := &Entry{Digest: digest, Size: size, Reference: ref, CreatedAt: time.Now().Unix()}
	entry.UsedAt = entry.CreatedAt
	if err := writeMeta(metaPath, entry); err != nil {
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
