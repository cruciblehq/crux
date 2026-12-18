//go:build !linux

package containerd

import (
	"runtime"

	"github.com/cruciblehq/crux/crex"
)

// Looks for access control lists below a directory. Only Linux has the
// snapshots the agent reads, so this fails with [ErrContainer].
func findACL(_ string) (string, error) {
	return "", crex.Fail(ErrContainer).
		Reason("%s has no snapshots to read access control lists from", crex.Safe(runtime.GOOS)).
		Blame(crex.BlameSystem).
		Err()
}
