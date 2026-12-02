package archive

import (
	"archive/tar"
	"errors"
	"io"
	"strings"

	"github.com/cruciblehq/utils-go/crex"
)

// Returns the contents of the regular file name in the archive r in format f.
//
// name is a path from the root of the archive. An entry written as name or as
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
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil, crex.Newf(ErrFileNotFound, "archive has no regular file %q", name)
		}
		if err != nil {
			return nil, crex.Wrap(ErrInvalidArchive, err)
		}
		if header.Typeflag != tar.TypeReg || strings.TrimPrefix(header.Name, "./") != name {
			continue
		}
		if header.Size > maxSize {
			return nil, crex.Newf(ErrFileTooLarge, "file %q in archive has %d bytes, more than the limit of %d", name, header.Size, maxSize)
		}
		data, err := io.ReadAll(tr)
		if err != nil {
			return nil, crex.Wrap(ErrInvalidArchive, err)
		}
		return data, nil
	}
}
