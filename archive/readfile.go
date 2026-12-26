package archive

import (
	"archive/tar"
	"errors"
	"io"
	"strings"

	"github.com/cruciblehq/crux/crex"
)

// Returns the contents of the regular file name in the archive r in format f.
//
// name is a path from the archive's root. An entry written as name or as
// "./name" matches. The first match is returned. Fails with [ErrFileNotFound]
// when the archive has no regular file by that name, and with [ErrFileTooLarge]
// when the file has more than maxSize bytes.
func ReadFile(r io.Reader, f Format, name string, maxSize int64) ([]byte, error) {
	dr, err := Decompress(r, f)
	if err != nil {
		return nil, crex.Wrap(ErrInvalidArchive, err)
	}
	defer dr.Close()

	tr := tar.NewReader(dr)
	header, err := findFile(tr, name)
	if err != nil {
		return nil, err
	}
	if header.Size > maxSize {
		return nil, crex.Newf(ErrFileTooLarge, "file %q in archive has %d bytes, more than the limit of %d", name, header.Size, maxSize)
	}
	data, err := io.ReadAll(tr)
	if err != nil {
		return nil, crex.Wrapf(ErrInvalidArchive, err, "file %q in the archive could not be read", name)
	}
	return data, nil
}

// Advances tr to the first regular file written as name or as "./name", and
// returns its header. Fails with [ErrFileNotFound] when there is none.
func findFile(tr *tar.Reader, name string) (*tar.Header, error) {
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil, crex.Newf(ErrFileNotFound, "archive has no regular file %q", name)
		}
		if err != nil {
			return nil, crex.Wrapf(ErrInvalidArchive, err, "the archive's entries could not be read")
		}
		if header.Typeflag == tar.TypeReg && strings.TrimPrefix(header.Name, "./") == name {
			return header, nil
		}
	}
}
