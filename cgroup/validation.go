package cgroup

import (
	"path"

	"github.com/cruciblehq/crux/crex"
)

// Checks that cgroup names a cgroup below the root of the hierarchy: a clean
// absolute path other than "/".
//
// Such a path cannot lead outside [Root], nor name the root cgroup, which
// holds every other. Fails with [ErrInvalidCgroup] otherwise.
func Validate(cgroup string) error {
	if !path.IsAbs(cgroup) || path.Clean(cgroup) != cgroup {
		return crex.Newf(ErrInvalidCgroup, "cgroup %q is not a clean absolute path", cgroup)
	}
	if cgroup == "/" {
		return crex.Newf(ErrInvalidCgroup, "cgroup %q is the root cgroup", cgroup)
	}
	return nil
}
