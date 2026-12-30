package containerd

import (
	"context"
	"crypto/rand"
	"fmt"

	containerd "github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/core/leases"
	"github.com/containerd/containerd/v2/core/snapshots"
	"github.com/opencontainers/image-spec/identity"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/crex"
)

// Suffixes appended to random IDs when naming writable snapshots.
const (
	snapshotIDSuffix    = "snapshot" // Suffix appended to random IDs when naming writable snapshots.
	emptySnapshotSuffix = "empty"    // Suffix appended to random IDs when naming the empty parents of snapshots.
)

// Returns image from ctx's namespace, with its layers unpacked.
func (a *Agent) unpackedImage(ctx context.Context, image agent.ImageID) (containerd.Image, error) {
	img, err := a.image(ctx, image)
	if err != nil {
		return nil, err
	}
	// Unpack is idempotent; safe to call even when layers are already present.
	if err := img.Unpack(ctx, overlayfsSnapshotter); err != nil {
		return nil, crex.Wrapf(ErrContainer, err, "the layers of image %s could not be unpacked", image)
	}
	return img, nil
}

// Prepares a writable snapshot for img under a new lease, with its files
// mapped onto ids, and returns the lease and the snapshot's key.
//
// The lease keeps the snapshot and its content alive for the container's
// lifetime. No container record references the snapshot until the container
// starts, so without a lease the garbage collector can remove it (and with it
// its directory on disk), which later breaks layer application.
func (a *Agent) leasedSnapshot(ctx context.Context, img containerd.Image, ids idBlock) (leases.Lease, string, error) {
	lease, err := a.conn.LeasesService().Create(ctx, leases.WithRandomID())
	if err != nil {
		return leases.Lease{}, "", crex.Wrapf(ErrContainer, err, "could not create lease")
	}
	snapshotID, err := a.prepareSnapshot(leases.WithLease(ctx, lease.ID), img, ids)
	if err != nil {
		_ = a.conn.LeasesService().Delete(ctx, lease)
		return leases.Lease{}, "", err
	}
	return lease, snapshotID, nil
}

// Prepares a new writable snapshot for img, with its files mapped onto ids,
// and returns its key.
//
// Computes the chain ID from img's diff IDs, then calls Prepare on the
// overlayfs snapshotter with that chain ID as parent. The snapshotter mounts
// the image's layers with the image's IDs mapped onto ids, so no file is
// changed and the layers stay shared. The container keeps the returned key,
// and [container.delete] deletes the snapshot.
func (a *Agent) prepareSnapshot(ctx context.Context, img containerd.Image, ids idBlock) (string, error) {
	diffIDs, err := img.RootFS(ctx)
	if err != nil {
		return "", crex.Wrapf(ErrContainer, err, "could not read image rootfs")
	}
	parent := identity.ChainID(diffIDs).String()
	if parent == "" {
		if parent, err = a.prepareEmptyParent(ctx); err != nil {
			return "", err
		}
	}

	snapshotID := fmt.Sprintf("%s-%s", rand.Text(), snapshotIDSuffix)
	mapped := snapshots.WithLabels(ids.snapshotLabels())
	if _, err := a.conn.SnapshotService(overlayfsSnapshotter).Prepare(ctx, snapshotID, parent, mapped); err != nil {
		return "", crex.Wrapf(ErrContainer, err, "the container's writable snapshot could not be prepared")
	}
	return snapshotID, nil
}

// Commits an empty snapshot, held by ctx's lease, and returns its key.
//
// Works as a parent of the snapshot for a container whose image has no layers.
// A snapshot without a parent is bound to its directory with the container's
// IDs mapped, which the instance's root cannot create files through. With a
// parent, the snapshotter uses an overlay, as for every other container. The
// container's own files are then in its upper directory, with its block's IDs,
// and the instance's root writes there directly.
func (a *Agent) prepareEmptyParent(ctx context.Context) (string, error) {
	sn := a.conn.SnapshotService(overlayfsSnapshotter)
	key := fmt.Sprintf("%s-%s", rand.Text(), emptySnapshotSuffix)
	active := fmt.Sprintf("%s-%s", key, snapshotIDSuffix)
	if _, err := sn.Prepare(ctx, active, ""); err != nil {
		return "", crex.Wrapf(ErrContainer, err, "an empty snapshot could not be prepared")
	}
	if err := sn.Commit(ctx, key, active); err != nil {
		_ = sn.Remove(ctx, active)
		return "", crex.Wrapf(ErrContainer, err, "an empty snapshot could not be committed")
	}
	return key, nil
}
