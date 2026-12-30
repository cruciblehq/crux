package containerd

import (
	"context"
	"io"

	"github.com/containerd/containerd/v2/pkg/namespaces"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/archive"
	"github.com/cruciblehq/crux/crex"
)

// Applies an uncompressed tar archive to the container's writable snapshot.
func (a *Agent) ImportContainerFiles(ctx context.Context, id agent.ContainerID, r io.Reader) (err error) {
	defer describe(&err, "failed to import files into container %s", id)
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
