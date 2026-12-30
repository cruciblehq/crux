package containerd

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"

	"github.com/containerd/containerd/v2/core/content"
	"github.com/containerd/containerd/v2/plugins/content/local"
	"github.com/opencontainers/go-digest"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/archive"
	"github.com/cruciblehq/crux/crex"
)

func contentStore(t *testing.T) content.Store {
	t.Helper()
	cs, err := local.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return cs
}

func TestUpdateContainerImageConfig(t *testing.T) {
	c := testAgent(t)
	id := addContainer(t, c, false)
	cfg := agent.ImageConfig{
		Cmd: []string{"serve"},
	}
	if err := c.UpdateContainerImageConfig(context.Background(), id, cfg); err != nil {
		t.Fatalf("UpdateContainerImageConfig() = %v", err)
	}
	got, err := c.ReadContainerImageConfig(context.Background(), id)
	if err != nil {
		t.Fatalf("ReadContainerImageConfig() = %v", err)
	}
	if len(got.Cmd) != 1 || got.Cmd[0] != "serve" {
		t.Errorf("Cmd = %v, want %v", got.Cmd, cfg.Cmd)
	}
}

func TestWriteLayerBlob(t *testing.T) {
	cs := contentStore(t)
	desc, err := writeLayerBlob(context.Background(), cs, ocispec.MediaTypeImageLayer, func(w io.Writer) error {
		_, err := w.Write([]byte("layer"))
		return err
	})
	if err != nil {
		t.Fatalf("writeLayerBlob() = %v", err)
	}
	if desc.MediaType != ocispec.MediaTypeImageLayer || desc.Digest != digest.FromString("layer") || desc.Size != 5 {
		t.Errorf("descriptor = %+v, want the layer's media type, digest, and size", desc)
	}
	data, err := content.ReadBlob(context.Background(), cs, desc)
	if err != nil || !bytes.Equal(data, []byte("layer")) {
		t.Errorf("blob = %q, %v, want %q", data, err, "layer")
	}
}

func TestWriteLayerBlobExisting(t *testing.T) {
	cs := contentStore(t)
	write := func(w io.Writer) error {
		_, err := w.Write([]byte("layer"))
		return err
	}
	first, err := writeLayerBlob(context.Background(), cs, ocispec.MediaTypeImageLayer, write)
	if err != nil {
		t.Fatal(err)
	}
	second, err := writeLayerBlob(context.Background(), cs, ocispec.MediaTypeImageLayer, write)
	if err != nil {
		t.Fatalf("writeLayerBlob() again = %v", err)
	}
	if second.Digest != first.Digest {
		t.Errorf("digest = %s, want %s", second.Digest, first.Digest)
	}
}

func TestWriteLayerBlobWriteFails(t *testing.T) {
	failure := crex.Fail(archive.ErrInvalidArchive).Reason("the layer could not be produced").Err()
	_, err := writeLayerBlob(context.Background(), contentStore(t), ocispec.MediaTypeImageLayer, func(io.Writer) error {
		return failure
	})
	if !errors.Is(err, archive.ErrInvalidArchive) || !errors.Is(err, ErrContainer) {
		t.Errorf("writeLayerBlob() = %v, want %v and %v", err, archive.ErrInvalidArchive, ErrContainer)
	}
}
