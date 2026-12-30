package containerd

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/containerd/containerd/v2/core/mount"
	ctrarchive "github.com/containerd/containerd/v2/pkg/archive"
	"github.com/containerd/continuity/fs"
	"github.com/opencontainers/go-digest"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	"github.com/cruciblehq/crux/archive"
	"github.com/cruciblehq/crux/crex"
)

// Suffix appended to random IDs when naming the views a diff reads a snapshot's
// parent through.
const parentViewSuffix = "parent"

// Prefix of the overlay mount option that names the directory holding a
// snapshot's own files.
const upperDirOption = "upperdir="

// Writes the files the container changed to the content store as a gzip layer,
// and returns it with its uncompressed content's digest.
//
// The changes are exactly what the snapshot's upper directory holds, so only
// those files are read, from that directory, with the IDs of the container's
// block, which the layer moves back to image IDs ([archive.ShiftAllIDs]). The
// parent is mounted read only and unmapped, only to tell an added file from a
// changed or removed one.
func (c *container) writeDiff(ctx context.Context) (ocispec.Descriptor, digest.Digest, error) {
	upper, err := c.upperDir(ctx)
	if err != nil {
		return ocispec.Descriptor{}, "", err
	}
	var layer ocispec.Descriptor
	var diffID digest.Digest
	err = c.withParentMounted(ctx, func(base string) error {
		var err error
		layer, diffID, err = c.writeLayerOfChanges(ctx, base, upper)
		return err
	})
	return layer, diffID, err
}

// Returns the directory on the instance that holds the files the container changed.
func (c *container) upperDir(ctx context.Context) (string, error) {
	mounts, err := c.conn.SnapshotService(c.snapshotter).Mounts(ctx, c.snapshotID)
	if err != nil {
		return "", crex.Wrapf(ErrContainer, err, "could not get snapshot mounts")
	}
	return upperDir(mounts)
}

// Whether the container changed any file, which leaves an entry in its upper
// directory.
//
// The snapshot's usage cannot tell, since it counts the upper directory
// itself, which every snapshot has.
func (c *container) hasChanges(ctx context.Context) (bool, error) {
	upper, err := c.upperDir(ctx)
	if err != nil {
		return false, err
	}
	f, err := os.Open(upper)
	if err != nil {
		return false, crex.Wrapf(ErrContainer, crex.Explain(err), "directory %s could not be opened", upper)
	}
	defer f.Close()
	_, err = f.Readdirnames(1)
	if errors.Is(err, io.EOF) {
		return false, nil
	}
	if err != nil {
		return false, crex.Wrapf(ErrContainer, crex.Explain(err), "directory %s could not be read", upper)
	}
	return true, nil
}

// Returns the upper directory of the overlay whose mounts are mounts, which
// holds the snapshot's files and nothing below it. Every container's snapshot
// has a parent, so it is an overlay ([Agent.prepareSnapshot]). Fails with
// [ErrContainer] for other mounts.
func upperDir(mounts []mount.Mount) (string, error) {
	if len(mounts) != 1 {
		return "", crex.Fail(ErrContainer).
			Reason("the snapshot has %d mounts, not one", crex.Safe(len(mounts))).
			Blame(crex.BlameDeveloper).
			Err()
	}
	m := mounts[0]
	for _, opt := range m.Options {
		if dir, ok := strings.CutPrefix(opt, upperDirOption); ok {
			return dir, nil
		}
	}
	return "", crex.Fail(ErrContainer).
		Reason("the snapshot's %s mount names no upper directory", m.Type).
		Blame(crex.BlameDeveloper).
		Err()
}

// Mounts the parent of the container's snapshot read only, with the image's
// own IDs, and calls f with the directory it is mounted at.
func (c *container) withParentMounted(ctx context.Context, f func(base string) error) error {
	sn := c.conn.SnapshotService(c.snapshotter)
	info, err := sn.Stat(ctx, c.snapshotID)
	if err != nil {
		return crex.Wrapf(ErrContainer, err, "could not read the snapshot")
	}
	key := fmt.Sprintf("%s-%s", rand.Text(), parentViewSuffix)
	mounts, err := sn.View(ctx, key, info.Parent)
	if err != nil {
		return crex.Wrapf(ErrContainer, err, "could not view the snapshot's parent")
	}
	// ctx's lease holds the view until it ends, when it fails to go now.
	defer func() { _ = sn.Remove(context.WithoutCancel(ctx), key) }()
	if err := mount.WithReadonlyTempMount(ctx, mounts, f); err != nil {
		return crex.Wrapf(ErrContainer, err, "the snapshot's parent could not be mounted")
	}
	return nil
}

// Writes the changes in upper, against base, as a gzip layer with the IDs of
// the container's block moved to image IDs, and returns it with the digest of
// its uncompressed content.
func (c *container) writeLayerOfChanges(ctx context.Context, base, upper string) (ocispec.Descriptor, digest.Digest, error) {
	digester := digest.SHA256.Digester()
	layer, err := writeLayerBlob(ctx, c.conn.ContentStore(), ocispec.MediaTypeImageLayerGzip, func(w io.Writer) error {
		return compressLayer(w, digester.Hash(), func(tw io.Writer) error {
			return shiftAllChanges(ctx, tw, base, upper, c.ids)
		})
	})
	if err != nil {
		return ocispec.Descriptor{}, "", err
	}
	return layer, digester.Digest(), nil
}

// Writes the changes in upper, against base, to w as an uncompressed tar
// archive, with the IDs of ids moved to image IDs.
//
// The changes are written on a goroutine of their own, through a pipe that
// [archive.ShiftAllIDs] reads. Returns once that goroutine has ended, so
// nothing reads base or upper afterwards.
func shiftAllChanges(ctx context.Context, w io.Writer, base, upper string, ids idBlock) error {
	pr, pw := io.Pipe()
	written := make(chan error, 1)
	go func() {
		err := crex.Catch(func() error {
			return writeAllChanges(ctx, pw, base, upper)
		})
		_ = pw.CloseWithError(err)
		written <- err
	}()
	err := archive.ShiftAllIDs(w, pr, uint32(ids), 0, mappedIDs)
	// Unblocks the writer when ShiftAllIDs stopped before the end.
	_ = pr.CloseWithError(io.ErrClosedPipe)
	// A writer that failed on its own caused the reader's failure; one that
	// failed on the closed pipe did not.
	if writeErr := <-written; writeErr != nil && !errors.Is(writeErr, io.ErrClosedPipe) {
		return writeErr
	}
	return err
}

// Writes what write writes to w, gzip compressed, and to uncompressed, as it
// is.
func compressLayer(w, uncompressed io.Writer, write func(io.Writer) error) error {
	gz, err := archive.Compress(w, archive.Gzip)
	if err != nil {
		return err
	}
	if err := write(io.MultiWriter(gz, uncompressed)); err != nil {
		_ = gz.Close()
		return err
	}
	if err := gz.Close(); err != nil {
		return crex.From(err).
			Reason("the end of the compressed layer could not be written").
			Err()
	}
	return nil
}

// Writes the changes an overlay's upper directory upper holds, against base,
// the directory of its lower layers, to w as an uncompressed tar archive.
//
// Removed files and directories whose content was replaced become OCI
// whiteouts. The archive is written by containerd's own writer, as for
// containerd's diffs.
func writeAllChanges(ctx context.Context, w io.Writer, base, upper string) error {
	cw := ctrarchive.NewChangeWriter(w, upper)
	err := fs.DiffDirChanges(ctx, base, upper, fs.DiffSourceOverlayFS, cw.HandleChange)
	if closeErr := cw.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return crex.From(err).
			Reason("the changes in %s could not be read", upper).
			Err()
	}
	return nil
}
