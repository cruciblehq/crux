package containerd

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"testing"

	"github.com/containerd/containerd/v2/core/content"
	"github.com/opencontainers/go-digest"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
)

type tarEntry struct {
	name string
	data string
}

func tarOf(t *testing.T, entries ...tarEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, e := range entries {
		hdr := &tar.Header{
			Name:     e.name,
			Mode:     0o644,
			Size:     int64(len(e.data)),
			Typeflag: tar.TypeReg,
		}
		if e.name[len(e.name)-1] == '/' {
			hdr.Typeflag = tar.TypeDir
			hdr.Mode = 0o755
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(e.data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func gzipOf(t *testing.T, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func putBlob(t *testing.T, cs content.Store, mediaType string, data []byte) ocispec.Descriptor {
	t.Helper()
	desc := ocispec.Descriptor{
		MediaType: mediaType,
		Digest:    digest.FromBytes(data),
		Size:      int64(len(data)),
	}
	if err := content.WriteBlob(context.Background(), cs, desc.Digest.String(), bytes.NewReader(data), desc); err != nil {
		t.Fatal(err)
	}
	return desc
}

func putLayer(t *testing.T, cs content.Store, entries ...tarEntry) ocispec.Descriptor {
	t.Helper()
	return putBlob(t, cs, ocispec.MediaTypeImageLayer, tarOf(t, entries...))
}

func readLayer(t *testing.T, cs content.Store, desc ocispec.Descriptor) []byte {
	t.Helper()
	lr, err := openLayerReader(context.Background(), cs, desc)
	if err != nil {
		t.Fatalf("openLayerReader() = %v", err)
	}
	data, err := io.ReadAll(lr)
	if err != nil {
		t.Fatal(err)
	}
	if err := lr.Close(); err != nil {
		t.Errorf("Close() = %v", err)
	}
	return data
}

func TestOpenLayerReaderTar(t *testing.T) {
	cs := contentStore(t)
	layer := tarOf(t, tarEntry{"a", "1"})
	got := readLayer(t, cs, putBlob(t, cs, ocispec.MediaTypeImageLayer, layer))
	if !bytes.Equal(got, layer) {
		t.Errorf("layer = %d bytes, want the %d bytes stored", len(got), len(layer))
	}
}

func TestOpenLayerReaderGzip(t *testing.T) {
	cs := contentStore(t)
	layer := tarOf(t, tarEntry{"a", "1"})
	got := readLayer(t, cs, putBlob(t, cs, ocispec.MediaTypeImageLayerGzip, gzipOf(t, layer)))
	if !bytes.Equal(got, layer) {
		t.Errorf("layer = %d bytes, want the %d bytes of the decompressed tar", len(got), len(layer))
	}
}

func TestOpenLayerReaderMissing(t *testing.T) {
	desc := ocispec.Descriptor{
		MediaType: ocispec.MediaTypeImageLayer,
		Digest:    digest.FromString("missing"),
		Size:      7,
	}
	_, err := openLayerReader(context.Background(), contentStore(t), desc)
	if !errors.Is(err, ErrContainer) {
		t.Errorf("openLayerReader() = %v, want %v", err, ErrContainer)
	}
}

func TestOpenLayerReaderInvalidGzip(t *testing.T) {
	cs := contentStore(t)
	desc := putBlob(t, cs, ocispec.MediaTypeImageLayerGzip, []byte("not gzip"))
	_, err := openLayerReader(context.Background(), cs, desc)
	if !errors.Is(err, ErrContainer) {
		t.Errorf("openLayerReader() = %v, want %v", err, ErrContainer)
	}
}
