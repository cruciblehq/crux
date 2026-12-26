package xos

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/cruciblehq/crux/crex"
)

// Name prefix of the temporary files [CreateAtomic] creates.
//
// A file with this prefix that is still present was left by a process that
// stopped before committing, and can be removed.
const TempPrefix = ".tmp-"

// File written under a temporary name and moved into place on commit.
//
// Readers never see a partial file: the destination either keeps its content
// or holds the complete new content. The data is synced to disk before the
// rename, so a crash cannot leave an empty or truncated file behind it.
type AtomicFile struct {
	f    *os.File    // Temporary file being written.
	mode os.FileMode // Permission mode set before the rename.
	done bool        // Whether Commit or Abort has run.
}

// Creates a temporary file in dir that becomes visible only on
// [AtomicFile.Commit].
//
// dir must be on the same file system as the final path, so the rename is
// atomic. The file gets mode when committed, independent of the umask.
func CreateAtomic(dir string, mode os.FileMode) (*AtomicFile, error) {
	f, err := os.CreateTemp(dir, fmt.Sprintf("%s*", TempPrefix))
	if err != nil {
		return nil, crex.From(crex.Explain(err)).
			Reason("a temporary file could not be created in %s", dir).
			Err()
	}
	return &AtomicFile{
		f:    f,
		mode: mode,
	}, nil
}

// Writes p to the temporary file.
func (a *AtomicFile) Write(p []byte) (int, error) {
	return a.f.Write(p)
}

// Reads len(p) bytes written to the temporary file, starting at off.
//
// Reading does not move the write position, so writes can continue. Fails
// after Commit or Abort.
func (a *AtomicFile) ReadAt(p []byte, off int64) (int, error) {
	return a.f.ReadAt(p, off)
}

// Syncs the data, applies the mode, and renames the file to dest.
//
// The temporary file is removed when any step fails. Calling Commit after
// Commit or Abort does nothing.
func (a *AtomicFile) Commit(dest string) error {
	if a.done {
		return nil
	}
	a.done = true
	name := a.f.Name()
	if err := a.finish(dest); err != nil {
		a.f.Close()
		os.Remove(name)
		return err
	}
	return nil
}

// Runs the steps of [AtomicFile.Commit].
func (a *AtomicFile) finish(dest string) error {
	name := a.f.Name()
	if err := a.f.Chmod(a.mode); err != nil {
		return fileError(err, "the mode of file %s could not be set", name)
	}
	if err := a.f.Sync(); err != nil {
		return fileError(err, "file %s could not be written to disk", name)
	}
	if err := a.f.Close(); err != nil {
		return fileError(err, "file %s could not be closed", name)
	}
	if err := os.Rename(name, dest); err != nil {
		return fileError(err, "file %s could not be moved to %s", name, dest)
	}
	return nil
}

// Returns err, a failure of the operating system on a file, with the reason
// format gives.
func fileError(err error, format string, args ...any) error {
	return crex.From(crex.Explain(err)).
		Reason(format, args...).
		Err()
}

// Closes and removes the temporary file.
//
// Calling Abort after Commit or Abort does nothing, so it is safe to defer.
func (a *AtomicFile) Abort() error {
	if a.done {
		return nil
	}
	a.done = true
	a.f.Close()
	if err := os.Remove(a.f.Name()); err != nil {
		return fileError(err, "temporary file %s could not be removed", a.f.Name())
	}
	return nil
}

// Writes data to path atomically with the given mode.
//
// The temporary file is created next to path. See [AtomicFile].
func WriteFile(path string, data []byte, mode os.FileMode) error {
	a, err := CreateAtomic(filepath.Dir(path), mode)
	if err != nil {
		return err
	}
	defer a.Abort()
	if _, err := a.Write(data); err != nil {
		return err
	}
	return a.Commit(path)
}
