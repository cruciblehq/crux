package archive

import (
	"compress/gzip"
	"io"

	"github.com/klauspost/compress/zstd"

	"github.com/cruciblehq/crux/utils/crex"
)

// Writer with a Close method that does nothing.
type nopWriteCloser struct {
	io.Writer
}

// Does nothing and returns nil.
func (nopWriteCloser) Close() error {
	return nil
}

// Returns a writer that compresses what is written to it into w in format f.
//
// The caller must close the returned writer to flush the compressed data. It
// does not close w.
func Compress(w io.Writer, f Format) (io.WriteCloser, error) {
	switch f {
	case Tar:
		return nopWriteCloser{w}, nil
	case Gzip:
		return gzip.NewWriter(w), nil
	case Zstd:
		return zstd.NewWriter(w)
	default:
		return nil, crex.Developerf(ErrUnsupportedFormat, "archive format %q is not one this package knows", crex.Safe(f))
	}
}

// Returns a reader that decompresses r from format f.
//
// The caller must close the returned reader to release its resources. It does
// not close r. A stream whose start is not valid in format f returns
// [ErrInvalidArchive].
func Decompress(r io.Reader, f Format) (io.ReadCloser, error) {
	switch f {
	case Tar:
		return io.NopCloser(r), nil
	case Gzip:
		gr, err := gzip.NewReader(r)
		if err != nil {
			return nil, crex.Wrapf(ErrInvalidArchive, err, "the stream is not valid gzip")
		}
		return gr, nil
	case Zstd:
		zr, err := zstd.NewReader(r)
		if err != nil {
			return nil, crex.Wrapf(ErrInvalidArchive, err, "the stream is not valid zstandard")
		}
		return zr.IOReadCloser(), nil
	default:
		return nil, crex.Developerf(ErrUnsupportedFormat, "archive format %q is not one this package knows", crex.Safe(f))
	}
}
