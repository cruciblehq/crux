package containerd

import (
	"context"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/crex"
)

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
			Reason("file %s has an access control list, which an image cannot store", path).
			Blame(crex.BlameUser).
			Public().
			Err()
	}
	return nil
}
