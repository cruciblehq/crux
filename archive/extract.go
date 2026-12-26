package archive

import (
	"archive/tar"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/xos"
)

// Description of errors from extracting an archive.
const descExtractArchive = "cannot extract archive"

// Extracts the archive r in format f into the new directory dest.
//
// The archive is extracted into a temporary directory next to dest, which is
// renamed to dest only once extraction succeeds, so dest never holds a partial
// tree. dest must not exist; if it does, the error wraps [os.ErrExist]. Parent
// directories are created as needed. dest gets mode [xos.DefaultDirMode].
func Extract(r io.Reader, dest string, f Format) error {
	if err := checkMissing(dest); err != nil {
		return err
	}
	tmp, err := tempDirFor(dest)
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)

	if err := extract(r, tmp, f); err != nil {
		return err
	}
	return moveIntoPlace(tmp, dest)
}

// Checks that dest does not exist. When it does, the error wraps [os.ErrExist].
func checkMissing(dest string) error {
	_, err := os.Lstat(dest)
	if err == nil {
		return crex.Fail(os.ErrExist).
			Description(descExtractArchive).
			Reason("%q exists", dest).
			Err()
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return crex.From(err).
			Description(descExtractArchive).
			Reason("the destination could not be checked").
			Err()
	}
	return nil
}

// Creates a temporary directory next to dest, creating dest's parent as needed,
// and returns its path.
func tempDirFor(dest string) (string, error) {
	parent := filepath.Dir(dest)
	if err := os.MkdirAll(parent, os.ModePerm); err != nil {
		return "", crex.From(err).
			Description(descExtractArchive).
			Reason("the parent directory could not be created").
			Err()
	}
	tmp, err := os.MkdirTemp(parent, fmt.Sprintf("%s*", xos.TempPrefix))
	if err != nil {
		return "", crex.From(err).
			Description(descExtractArchive).
			Reason("a temporary directory could not be created").
			Err()
	}
	return tmp, nil
}

// Gives tmp, an extracted tree, mode [xos.DefaultDirMode] and renames it to
// dest.
func moveIntoPlace(tmp, dest string) error {
	if err := os.Chmod(tmp, xos.DefaultDirMode); err != nil {
		return crex.From(err).
			Description(descExtractArchive).
			Reason("the mode of the directory could not be set").
			Err()
	}
	if err := os.Rename(tmp, dest); err != nil {
		return crex.From(err).
			Description(descExtractArchive).
			Reason("the extracted tree could not be moved into place").
			Err()
	}
	return nil
}

// Extracts the archive r in format f into dir, adding to what it holds.
//
// dir is created if it does not exist. Entries replace files of the same name.
// Nothing is removed when extraction fails, so dir may then hold part of the
// archive.
func ExtractInto(r io.Reader, dir string, f Format) error {
	if err := os.MkdirAll(dir, os.ModePerm); err != nil {
		return crex.From(err).
			Description(descExtractArchive).
			Reason("the directory could not be created").
			Err()
	}
	return extract(r, dir, f)
}

// Decompresses r in format f and extracts its entries into the directory dest.
func extract(r io.Reader, dest string, f Format) error {
	dr, err := Decompress(r, f)
	if err != nil {
		return crex.From(err).
			Description(descExtractArchive).
			Err()
	}
	defer dr.Close()

	return crex.From(crex.Explain(readTar(tar.NewReader(dr), dest))).
		Description(descExtractArchive).
		Err()
}

// Reads tar entries and extracts them to dest.
//
// Validates each entry path for security before extraction. Returns the first
// error encountered or nil on successful completion. The tar reader is read
// sequentially until the end of the archive or an error occurs. The caller is
// responsible for closing the underlying decompression reader.
func readTar(tr *tar.Reader, dest string) error {
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return crex.Wrap(ErrInvalidArchive, err)
		}
		if err := extractChecked(header, tr, dest); err != nil {
			return crex.AtName(err, "entry", header.Name)
		}
	}
}

// Extracts header's entry, read from tr, into dest, once its path is
// checked to stay inside dest. The entry for dest itself is skipped.
func extractChecked(header *tar.Header, tr *tar.Reader, dest string) error {
	target, err := validateAndJoinPath(dest, header.Name)
	if err != nil {
		return err
	}
	if target == "" {
		return nil
	}
	if err := validateAllPathComponents(dest, filepath.Dir(target)); err != nil {
		return err
	}
	return extractEntry(header, tr, dest, target)
}

// Extracts a single tar entry to target.
//
// Handles directories, regular files, symlinks, and hard links. PAX extended
// headers and GNU long name headers are skipped. Returns [ErrUnsupportedFileType]
// for all other entry types (devices, FIFOs, etc.).
func extractEntry(header *tar.Header, tr *tar.Reader, dest, target string) error {
	switch header.Typeflag {
	case tar.TypeDir:
		return createDir(target, os.FileMode(header.Mode)&os.ModePerm)

	case tar.TypeReg:
		if err := removeExisting(target); err != nil {
			return err
		}
		return extractFile(tr, target, os.FileMode(header.Mode)&os.ModePerm)

	case tar.TypeSymlink:
		return extractSymlink(header, dest, target)

	case tar.TypeLink:
		return extractHardlink(header, dest, target)

	case tar.TypeXHeader, tar.TypeXGlobalHeader, tar.TypeGNULongName, tar.TypeGNULongLink:
		return nil

	default:
		return crex.Newf(ErrUnsupportedFileType, "entry type %q is not a file, a directory, or a link", string(header.Typeflag))
	}
}

// Creates header's symlink at target, once link is checked as inside dest.
func extractSymlink(header *tar.Header, dest, target string) error {
	if err := validateSymlink(dest, target, header.Linkname); err != nil {
		return err
	}
	if err := createDir(filepath.Dir(target), os.ModePerm); err != nil {
		return err
	}
	if err := removeExisting(target); err != nil {
		return err
	}
	if err := os.Symlink(header.Linkname, target); err != nil {
		return crex.From(crex.Explain(err)).
			Reason("symlink %s could not be created", target).
			Err()
	}
	return nil
}

// Creates header's hard link at target, once its link is checked to stay
// inside dest.
func extractHardlink(header *tar.Header, dest, target string) error {
	linkTarget, err := validateHardlink(dest, header.Linkname)
	if err != nil {
		return err
	}
	if err := createDir(filepath.Dir(target), os.ModePerm); err != nil {
		return err
	}
	if err := removeExisting(target); err != nil {
		return err
	}
	if err := os.Link(linkTarget, target); err != nil {
		return crex.From(crex.Explain(err)).
			Reason("hard link %s could not be created", target).
			Err()
	}
	return nil
}

// Removes what is at target unless it is a directory.
//
// A new entry then replaces an existing file or symlink instead of writing
// through it, so a symlink cannot redirect the write outside the destination.
func removeExisting(target string) error {
	info, err := os.Lstat(target)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return crex.From(crex.Explain(err)).
			Reason("file %s could not be checked", target).
			Err()
	}
	if info.IsDir() {
		return nil
	}
	if err := os.Remove(target); err != nil {
		return crex.From(crex.Explain(err)).
			Reason("file %s could not be removed", target).
			Err()
	}
	return nil
}

// Creates the directory dir with mode perm, and its parents as needed.
func createDir(dir string, perm os.FileMode) error {
	if err := os.MkdirAll(dir, perm); err != nil {
		return crex.From(crex.Explain(err)).
			Reason("directory %s could not be created", dir).
			Err()
	}
	return nil
}

// Extracts a regular file from r to target with the given mode.
//
// Creates parent directories as needed with [os.ModePerm], subject to the
// process umask.
func extractFile(r io.Reader, target string, mode os.FileMode) error {
	if err := createDir(filepath.Dir(target), os.ModePerm); err != nil {
		return err
	}

	f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return crex.From(crex.Explain(err)).
			Reason("file %s could not be opened", target).
			Err()
	}
	if _, err := io.Copy(f, r); err != nil {
		_ = f.Close()
		return crex.From(crex.Explain(err)).
			Reason("the entry's data could not be copied to file %s", target).
			Err()
	}
	if err := f.Close(); err != nil {
		return crex.From(crex.Explain(err)).
			Reason("file %s could not be closed", target).
			Err()
	}
	return nil
}
