package archive

import (
	"archive/tar"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/cruciblehq/crux/crex"
)

// Description of errors from writing a rebased archive.
const descWriteArchive = "cannot write archive"

// Copies every entry of the uncompressed tar stream r to w, renaming the
// entries at from so they sit at to instead.
//
// from and to are slash-separated paths inside the archive; leading slashes
// are ignored, so "/" and the empty path both name the archive root. The entry
// named from is renamed to, whether it is a file or a directory, and an entry
// inside from keeps its path relative to from under to. A from of "/" names
// the root, so every entry is placed under to. Other entries keep their names.
// Hard link targets are renamed the same way, so links stay valid. The entry
// for the archive root is dropped. All other header fields are kept, except
// the tar format, which the writer picks again.
func Rebase(w io.Writer, r io.Reader, from, to string) error {
	from, to = cleanName(from), cleanName(to)

	tr := tar.NewReader(r)
	tw := tar.NewWriter(w)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return crex.Wrap(ErrInvalidArchive, err)
		}
		if !rebaseHeader(hdr, from, to) {
			continue
		}
		if err := copyEntry(tw, hdr, tr); err != nil {
			return err
		}
	}
	if err := tw.Close(); err != nil {
		return crex.From(err).
			Description(descWriteArchive).
			Reason("the end of the archive could not be written").
			Err()
	}
	return nil
}

// Renames hdr's entry, and a hard link's target, as [rebaseName] does. Returns
// false for the archive root's entry, which is dropped.
func rebaseHeader(hdr *tar.Header, from, to string) bool {
	name := rebaseName(cleanName(hdr.Name), from, to)
	if name == "" {
		return false
	}
	hdr.Name = name
	if hdr.Typeflag == tar.TypeDir {
		hdr.Name = fmt.Sprintf("%s/", name)
	}
	if hdr.Typeflag == tar.TypeLink {
		hdr.Linkname = rebaseName(cleanName(hdr.Linkname), from, to)
	}
	hdr.Format = tar.FormatUnknown
	return true
}

// Writes hdr to tw, followed by the content of its entry, read from r.
func copyEntry(tw *tar.Writer, hdr *tar.Header, r io.Reader) error {
	if err := tw.WriteHeader(hdr); err != nil {
		return crex.From(err).
			Description(descWriteArchive).
			Reason("the header of an entry could not be written").
			Err()
	}
	if _, err := io.Copy(tw, r); err != nil {
		return crex.From(err).
			Description(descWriteArchive).
			Reason("an entry could not be copied").
			Err()
	}
	return nil
}

// Returns name with the path from replaced by to.
//
// The path from itself becomes to, and a path inside from keeps its part
// relative to from under to. Names outside from are returned unchanged. The
// archive root stays empty.
func rebaseName(name, from, to string) string {
	if name == "" {
		return ""
	}
	if from != "" {
		if name == from {
			return to
		}
		rest, ok := strings.CutPrefix(name, fmt.Sprintf("%s/", from))
		if !ok {
			return name
		}
		name = rest
	}
	return path.Join(to, name)
}
