package containerd

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"runtime"
	"testing"

	containerd "github.com/containerd/containerd/v2/client"
	"github.com/opencontainers/go-digest"
	specs "github.com/opencontainers/image-spec/specs-go"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	"github.com/cruciblehq/crux/agent"
)

func TestImportImageLeaseNotFound(t *testing.T) {
	c := testAgent(t)
	if _, err := c.ImportImage(context.Background(), "missing", nil); !errors.Is(err, agent.ErrLeaseNotFound) {
		t.Errorf("ImportImage() = %v, want %v", err, agent.ErrLeaseNotFound)
	}
}

// A file of a test image's layer.
type testFile struct {
	name string
	mode int64
	data []byte
}

// Builds an OCI image archive for this machine's platform, with config, and
// with one layer that holds files, or no layer when files is empty.
func testImageArchive(t *testing.T, files []testFile, config ocispec.ImageConfig) []byte {
	t.Helper()
	var out bytes.Buffer
	tw := tar.NewWriter(&out)
	addBlob := func(data []byte) digest.Digest {
		d := digest.FromBytes(data)
		writeTarFile(t, tw, testFile{name: fmt.Sprintf("blobs/sha256/%s", d.Encoded()), mode: 0o644, data: data})
		return d
	}
	var layers []ocispec.Descriptor
	var diffIDs []digest.Digest
	if len(files) > 0 {
		layer := testLayer(t, files)
		d := addBlob(layer)
		layers = append(layers, ocispec.Descriptor{
			MediaType: ocispec.MediaTypeImageLayer,
			Digest:    d,
			Size:      int64(len(layer)),
		})
		diffIDs = append(diffIDs, d)
	}
	imageConfig := marshalJSON(t, ocispec.Image{
		Platform: ocispec.Platform{
			OS:           runtime.GOOS,
			Architecture: runtime.GOARCH,
		},
		Config: config,
		RootFS: ocispec.RootFS{
			Type:    "layers",
			DiffIDs: diffIDs,
		},
	})
	configDigest := addBlob(imageConfig)
	manifest := marshalJSON(t, ocispec.Manifest{
		Versioned: specs.Versioned{SchemaVersion: 2},
		MediaType: ocispec.MediaTypeImageManifest,
		Config: ocispec.Descriptor{
			MediaType: ocispec.MediaTypeImageConfig,
			Digest:    configDigest,
			Size:      int64(len(imageConfig)),
		},
		Layers: layers,
	})
	manifestDigest := addBlob(manifest)
	writeTarFile(t, tw, testFile{name: ocispec.ImageLayoutFile, mode: 0o644, data: marshalJSON(t, ocispec.ImageLayout{Version: ocispec.ImageLayoutVersion})})
	writeTarFile(t, tw, testFile{name: ocispec.ImageIndexFile, mode: 0o644, data: marshalJSON(t, ocispec.Index{
		Versioned: specs.Versioned{SchemaVersion: 2},
		MediaType: ocispec.MediaTypeImageIndex,
		Manifests: []ocispec.Descriptor{{
			MediaType: ocispec.MediaTypeImageManifest,
			Digest:    manifestDigest,
			Size:      int64(len(manifest)),
		}},
	})})
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func testLayer(t *testing.T, files []testFile) []byte {
	t.Helper()
	var out bytes.Buffer
	tw := tar.NewWriter(&out)
	for _, f := range files {
		writeTarFile(t, tw, f)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func writeTarFile(t *testing.T, tw *tar.Writer, f testFile) {
	t.Helper()
	hdr := &tar.Header{
		Name: f.name,
		Mode: f.mode,
		Size: int64(len(f.data)),
	}
	if err := tw.WriteHeader(hdr); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(f.data); err != nil {
		t.Fatal(err)
	}
}

// OCI types carry tags for encoding/json, the encoder they are written for.
func marshalJSON(t *testing.T, v any) []byte {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func importTestImage(t *testing.T, a *Agent, files map[string]string) containerd.Image {
	t.Helper()
	var layer []testFile
	for name, content := range files {
		layer = append(layer, testFile{name: name, mode: 0o644, data: []byte(content)})
	}
	archive := testImageArchive(t, layer, ocispec.ImageConfig{})
	img, err := a.importArchive(context.Background(), bytes.NewReader(archive))
	if err != nil {
		t.Fatalf("importArchive() = %v", err)
	}
	return img
}
