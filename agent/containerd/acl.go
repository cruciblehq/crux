package containerd

import (
	"context"
	"strings"

	"github.com/containerd/containerd/v2/core/mount"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/crex"
)

// Prefix of the overlay mount option that names the directory holding a
// snapshot's own files.
const upperDirOption = "upperdir="

// Fails when a file the container changed has an access control list.
//
// containerd's diff does not record access control lists, and a file that
// loses one falls back to its mode bits, whose group bits then hold the
// list's mask, so committing it could widen who may use the file. Fails with
// [agent.ErrUnsupportedFile] naming the first such file.
func (c *container) refuseAllACLs(ctx context.Context) error {
	dir, err := c.upperDir(ctx)
	if err != nil {
		return err
	}
	path, err := findACL(dir)
	if err != nil {
		return err
	}
	if path != "" {
		return crex.Fail(agent.ErrUnsupportedFile).
			Description("cannot commit the container").
			Reason("file %s has an access control list, which an image cannot store", path).
			Recovery("Remove the access control lists the build sets, such as with setfacl -b, then build again.").
			Blame(crex.BlameUser).
			Public().
			Err()
	}
	return nil
}

// Returns the upper directory of the overlay whose mounts are mounts, which
// holds the files of the snapshot and nothing below it. Every container's
// snapshot has a parent, so it is an overlay ([Agent.prepareSnapshot]). Fails
// with [ErrContainer] for other mounts.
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
