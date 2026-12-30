package archive

import (
	"archive/tar"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"

	"github.com/cruciblehq/crux/crex"
)

// Writes src to w as an archive in format f, with src placed at name.
//
// name is a slash-separated path inside the archive; leading slashes are
// ignored, so "/" and the empty path both name the archive root. When src
// is a directory, its contents are archived under name with names relative
// to src, and a name other than the root also gets its own directory entry.
// When src is a file, it is archived as name, or under its base name when
// name is the root. Only regular files and directories are archivable;
// anything else returns [ErrUnsupportedFileType]. Permissions are kept
// with the setuid, setgid, and sticky bits removed.
func Write(w io.Writer, src, name string, f Format) error {
	cw, err := Compress(w, f)
	if err != nil {
		return err
	}
	tw := tar.NewWriter(cw)
	err = writeTree(tw, src, name)
	if err == nil {
		err = tw.Close()
	}
	if closeErr := cw.Close(); err == nil {
		err = closeErr
	}
	return crex.From(crex.Explain(err)).
		Description("failed to write archive").
		Err()
}

// Writes the file or directory tree at src to tw at name.
func writeTree(tw *tar.Writer, src, name string) error {
	info, err := os.Lstat(src)
	if err != nil {
		return crex.From(crex.Explain(err)).
			Reason("file %s could not be checked", src).
			Err()
	}
	name = cleanName(name)
	if info.IsDir() {
		return writeDir(tw, src, name)
	}
	if name == "" {
		name = filepath.Base(src)
	}
	return writeEntry(tw, src, name, info)
}

// Writes the directory tree at src to tw, with names relative to src under
// prefix. src itself gets an entry unless prefix is the archive root.
func writeDir(tw *tar.Writer, src, prefix string) error {
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		name := path.Join(prefix, filepath.ToSlash(rel))
		if name == "." {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		return writeEntry(tw, p, name, info)
	})
	return crex.From(crex.Explain(err)).
		Reason("directory %s could not be read", src).
		Err()
}

// Writes the file or directory at p to tw as the entry name.
func writeEntry(tw *tar.Writer, p, name string, info fs.FileInfo) error {
	mode := info.Mode()
	if !mode.IsRegular() && !mode.IsDir() {
		return crex.Newf(ErrUnsupportedFileType, "%q is not a regular file or directory", p)
	}

	header, err := tar.FileInfoHeader(info, "")
	if err != nil {
		return crex.From(err).
			Reason("the header of entry %q could not be built", name).
			Err()
	}
	header.Name = name
	if mode.IsDir() {
		header.Name = fmt.Sprintf("%s/", name)
	}
	header.Mode = int64(mode.Perm())

	if err := tw.WriteHeader(header); err != nil {
		return crex.From(crex.Explain(err)).
			Reason("the header of entry %q could not be written to the archive", name).
			Err()
	}
	if mode.IsRegular() {
		return copyFile(tw, p)
	}
	return nil
}

// Copies the contents of the file at p to w.
func copyFile(w io.Writer, p string) error {
	f, err := os.Open(p)
	if err != nil {
		return crex.From(crex.Explain(err)).
			Reason("file %s could not be opened", p).
			Err()
	}
	defer f.Close()

	if _, err := io.Copy(w, f); err != nil {
		return crex.From(crex.Explain(err)).
			Reason("file %s could not be copied to the archive", p).
			Err()
	}
	return nil
}

// Returns a slash-separated archive name without leading slashes or dot
// segments. The archive's root is the empty string.
func cleanName(name string) string {
	return path.Clean(fmt.Sprintf("/%s", filepath.ToSlash(name)))[1:]
}
