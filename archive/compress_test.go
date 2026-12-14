package archive

import (
	"bytes"
	"errors"
	"io"
	"testing"

	"github.com/klauspost/compress/zstd"
)

func compressBytes(t *testing.T, data []byte, f Format) *bytes.Buffer {
	t.Helper()

	var buf bytes.Buffer
	cw, err := Compress(&buf, f)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cw.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := cw.Close(); err != nil {
		t.Fatal(err)
	}
	return &buf
}

func decompressAll(t *testing.T, r io.Reader, f Format) []byte {
	t.Helper()

	dr, err := Decompress(r, f)
	if err != nil {
		t.Fatal(err)
	}
	defer dr.Close()
	out, err := io.ReadAll(dr)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func zstdBytes(t *testing.T, data []byte) *bytes.Reader {
	t.Helper()

	var buf bytes.Buffer
	zw, err := zstd.NewWriter(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := zw.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return bytes.NewReader(buf.Bytes())
}

func TestCompressUnsupportedFormat(t *testing.T) {
	if _, err := Compress(io.Discard, Format("rar")); !errors.Is(err, ErrUnsupportedFormat) {
		t.Fatalf("Compress() = %v, want %v", err, ErrUnsupportedFormat)
	}
}

func TestDecompressUnsupportedFormat(t *testing.T) {
	if _, err := Decompress(bytes.NewReader(nil), Format("rar")); !errors.Is(err, ErrUnsupportedFormat) {
		t.Fatalf("Decompress() = %v, want %v", err, ErrUnsupportedFormat)
	}
}
