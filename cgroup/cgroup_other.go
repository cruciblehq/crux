//go:build !linux

package cgroup

import (
	"context"
	"os/exec"
	"runtime"

	"github.com/cruciblehq/crux/crex"
)

// Reason of every failure on this platform, with %s for its name.
const reasonNoCgroups = "%s has no cgroups"

// Creates cgroup. Only Linux has cgroups, so this fails with
// [ErrUnsupportedPlatform].
func Create(_ string) error {
	return crex.Newf(ErrUnsupportedPlatform, reasonNoCgroups, crex.Safe(runtime.GOOS))
}

// Removes cgroup. Only Linux has cgroups, so this fails with
// [ErrUnsupportedPlatform].
func Remove(_ string) error {
	return crex.Newf(ErrUnsupportedPlatform, reasonNoCgroups, crex.Safe(runtime.GOOS))
}

// Starts cmd in cgroup. Only Linux has cgroups, so this fails with
// [ErrUnsupportedPlatform].
func Start(_ *exec.Cmd, _ string) error {
	return crex.Newf(ErrUnsupportedPlatform, reasonNoCgroups, crex.Safe(runtime.GOOS))
}

// Kills the processes of cgroup. Only Linux has cgroups, so this fails with
// [ErrUnsupportedPlatform].
func Kill(_ context.Context, _ string) error {
	return crex.Newf(ErrUnsupportedPlatform, reasonNoCgroups, crex.Safe(runtime.GOOS))
}
