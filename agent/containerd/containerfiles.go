package containerd

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"

	"github.com/containerd/containerd/v2/core/content"
	"github.com/containerd/containerd/v2/pkg/namespaces"
	"github.com/containerd/errdefs"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/crex"
)

// Applies an uncompressed tar archive to the writable snapshot of the container.
func (a *Agent) ImportContainerFiles(ctx context.Context, id agent.ContainerID, r io.Reader) (err error) {
	defer tagUnavailable(&err)
	if err := a.checkOpen(); err != nil {
		return err
	}
	ctr, release, err := a.container(id)
	if err != nil {
		return err
	}
	defer release()
	return ctr.importFiles(ctx, r)
}

// Applies an uncompressed tar archive to the container's writable snapshot.
//
// r must be an uncompressed tar archive. Entries are applied as absolute paths
// within the container filesystem, preserving all permissions, ownership, and
// timestamps. OCI whiteout entries follow standard layer semantics. Changes
// accumulate in the snapshot. The container's main process is not affected.
// The tar is written to the content store and applied by the containerd diff
// service, which mounts the snapshot itself. The agent never mounts the snapshot.
func (c *container) importFiles(ctx context.Context, r io.Reader) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	ctx = namespaces.WithNamespace(ctx, c.namespace)

	leaseCtx, done, err := c.conn.WithLease(ctx)
	if err != nil {
		return crex.Wrapf(ErrContainer, err, "could not create lease")
	}
	defer done(ctx)

	mounts, err := c.conn.SnapshotService(c.snapshotter).Mounts(leaseCtx, c.snapshotID)
	if err != nil {
		return crex.Wrapf(ErrContainer, err, "could not get snapshot mounts")
	}

	desc, err := writeLayerBlob(leaseCtx, c.conn.ContentStore(), r)
	if err != nil {
		return err
	}

	if _, err := c.conn.DiffService().Apply(leaseCtx, desc, mounts); err != nil {
		return crex.Wrapf(ErrContainer, err, "could not apply layer tar")
	}

	return nil
}

// Writes an uncompressed tar stream into the content store and returns a layer
// descriptor referencing it.
//
// The digest and size are computed while the stream is written, so the caller
// need not know them in advance. The descriptor uses the uncompressed OCI layer
// media type, so the diff service can apply it. An existing blob with the
// same digest is treated as success.
func writeLayerBlob(ctx context.Context, cs content.Store, r io.Reader) (ocispec.Descriptor, error) {
	ref := fmt.Sprintf("copy-layer-%s", rand.Text())
	w, err := content.OpenWriter(ctx, cs, content.WithRef(ref))
	if err != nil {
		return ocispec.Descriptor{}, crex.Wrapf(ErrContainer, err, "could not open content writer")
	}
	defer w.Close()

	n, err := io.Copy(w, r)
	if err != nil {
		return ocispec.Descriptor{}, crex.Wrapf(ErrContainer, err, "could not write layer blob")
	}

	if err := w.Commit(ctx, n, ""); err != nil && !errdefs.IsAlreadyExists(err) {
		return ocispec.Descriptor{}, crex.Wrapf(ErrContainer, err, "could not commit layer blob")
	}

	return ocispec.Descriptor{
		MediaType: ocispec.MediaTypeImageLayer,
		Digest:    w.Digest(),
		Size:      n,
	}, nil
}
