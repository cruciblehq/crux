//go:build !windows

package file

import (
	"syscall"

	"github.com/cruciblehq/crux/utils/crex"
)

// Returns the fraction of the file system holding path that is in use, from
// 0 to 1.
//
// Space reserved for the superuser counts as used, since other users cannot
// write to it.
func DiskUsage(path string) (float64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, crex.From(err).
			Description("cannot read disk usage").
			Reason("the file system holding %s could not be read", path).
			Err()
	}
	if st.Blocks == 0 {
		return 0, nil
	}
	return 1 - float64(st.Bavail)/float64(st.Blocks), nil
}
