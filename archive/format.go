package archive

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"strings"

	"github.com/cruciblehq/crux/utils/crex"
)

// Compression applied to a tar archive.
type Format string

const (
	Tar  Format = "tar"  // Plain tar, no compression (.tar).
	Gzip Format = "gzip" // Gzip compression (.tar.gz, .tgz).
	Zstd Format = "zstd" // Zstandard compression (.tar.zst).
)

const (
	extTar  = ".tar"     // File extension for plain tar archives.
	extGzip = ".tar.gz"  // File extension for tar archives compressed with Gzip.
	extTgz  = ".tgz"     // Short file extension for tar archives compressed with Gzip.
	extZstd = ".tar.zst" // File extension for tar archives compressed with Zstandard.
)

// Leading bytes of compressed streams.
var (
	gzipMagic = []byte{0x1f, 0x8b}             // Gzip member header.
	zstdMagic = []byte{0x28, 0xb5, 0x2f, 0xfd} // Zstandard frame header.
)

// Returns the format as plain text, such as "gzip".
func (f Format) String() string {
	return string(f)
}

// Returns the format named by the extension of a file name.
//
// The check ignores letter case. Returns [ErrUnsupportedFormat] if the
// extension is not one of the extensions listed in [Format].
func FormatOfName(name string) (Format, error) {
	lower := strings.ToLower(name)
	switch {
	case strings.HasSuffix(lower, extZstd):
		return Zstd, nil
	case strings.HasSuffix(lower, extGzip), strings.HasSuffix(lower, extTgz):
		return Gzip, nil
	case strings.HasSuffix(lower, extTar):
		return Tar, nil
	default:
		return Tar, crex.Newf(ErrUnsupportedFormat, "unknown archive extension in %q", name)
	}
}

// Finds the format of a stream from its leading bytes.
//
// Returns the format and a reader that yields the whole stream, including the
// bytes inspected. A stream that is not Gzip or Zstandard is reported as [Tar].
func DetectFormat(r io.Reader) (Format, io.Reader, error) {
	br := bufio.NewReader(r)
	head, err := br.Peek(len(zstdMagic))
	if err != nil && !errors.Is(err, io.EOF) {
		return Tar, br, crex.From(err).
			Description("cannot detect archive format").
			Reason("the start of the stream could not be read").
			Err()
	}
	switch {
	case bytes.HasPrefix(head, zstdMagic):
		return Zstd, br, nil
	case bytes.HasPrefix(head, gzipMagic):
		return Gzip, br, nil
	default:
		return Tar, br, nil
	}
}
