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
	"github.com/cruciblehq/crux/archive"
	"github.com/cruciblehq/crux/crex"
)

// Applies an uncompressed tar archive to the container's writable snapshot.
func (a *Agent) ImportContainerFiles(ctx context.Context, id agent.ContainerID, r io.Reader) (err error) {
	defer describe(&err, "cannot import files into container %s", id)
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
// within the container filesystem, preserving all permissions, timestamps, and
// ownership, which moves from image IDs to the IDs of the container's block
// ([archive.ShiftAllIDs]). OCI whiteout entries follow standard layer semantics.
// Changes accumulate in the snapshot. The container's main process is not
// affected. The tar is written to the content store and applied by the
// containerd diff service, which mounts the snapshot itself. The agent never
// mounts the snapshot. Fails with [archive.ErrInvalidArchive] when an entry
// belongs to an ID the container does not map.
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

	desc, err := writeLayerBlob(leaseCtx, c.conn.ContentStore(), ocispec.MediaTypeImageLayer, func(w io.Writer) error {
		return archive.ShiftAllIDs(w, r, 0, uint32(c.ids), mappedIDs)
	})
	if err != nil {
		return err
	}

	if _, err := c.conn.DiffService().Apply(leaseCtx, desc, mounts); err != nil {
		return crex.Wrapf(ErrContainer, err, "could not apply layer tar")
	}

	return nil
}

// Writes the layer write produces into the content store, and returns a
// descriptor of it with mediaType.
//
// The digest and size are computed while the layer is written, so the caller
// need not know them in advance. An existing blob with the same digest is
// treated as success.
func writeLayerBlob(ctx context.Context, cs content.Store, mediaType string, write func(io.Writer) error) (ocispec.Descriptor, error) {
	ref := fmt.Sprintf("layer-%s", rand.Text())
	w, err := content.OpenWriter(ctx, cs, content.WithRef(ref))
	if err != nil {
		return ocispec.Descriptor{}, crex.Wrapf(ErrContainer, err, "could not open content writer")
	}
	defer w.Close()

	if err := write(w); err != nil {
		return ocispec.Descriptor{}, crex.Wrapf(ErrContainer, err, "could not write layer blob")
	}
	st, err := w.Status()
	if err != nil {
		return ocispec.Descriptor{}, crex.Wrapf(ErrContainer, err, "could not read the size of the layer blob")
	}
	if err := w.Commit(ctx, st.Offset, ""); err != nil && !errdefs.IsAlreadyExists(err) {
		return ocispec.Descriptor{}, crex.Wrapf(ErrContainer, err, "could not commit layer blob")
	}

	return ocispec.Descriptor{
		MediaType: mediaType,
		Digest:    w.Digest(),
		Size:      st.Offset,
	}, nil
}
