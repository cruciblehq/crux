//go:build !linux

package cgroup

import (
	"os/exec"
	"runtime"

	"github.com/cruciblehq/crux/utils/crex"
)

// Starts cmd in cgroup. Only Linux has cgroups, so this fails with
// [ErrUnsupportedPlatform].
func Start(_ *exec.Cmd, _ string) error {
	return crex.Newf(ErrUnsupportedPlatform, "%s has no cgroups", crex.Safe(runtime.GOOS))
}
