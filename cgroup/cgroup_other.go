//go:build !linux

package cgroup

import (
	"os/exec"
	"runtime"

	"github.com/cruciblehq/crux/crex"
)

// Creates cgroup. Only Linux has cgroups, so this fails with
// [ErrUnsupportedPlatform].
func Create(_ string) error {
	return crex.Newf(ErrUnsupportedPlatform, "%s has no cgroups", crex.Safe(runtime.GOOS))
}

// Removes cgroup. Only Linux has cgroups, so this fails with
// [ErrUnsupportedPlatform].
func Remove(_ string) error {
	return crex.Newf(ErrUnsupportedPlatform, "%s has no cgroups", crex.Safe(runtime.GOOS))
}

// Starts cmd in cgroup. Only Linux has cgroups, so this fails with
// [ErrUnsupportedPlatform].
func Start(_ *exec.Cmd, _ string) error {
	return crex.Newf(ErrUnsupportedPlatform, "%s has no cgroups", crex.Safe(runtime.GOOS))
}
