//go:build linux

package cgroup

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"github.com/cruciblehq/crux/utils/crex"
)

// Description of errors from [Start].
const descStart = "cannot start a process in a cgroup"

// Starts cmd with its process in cgroup, which must exist.
//
// The kernel creates the process inside the cgroup (CLONE_INTO_CGROUP, Linux
// 5.7 and later), so it runs no code anywhere else. Sets the cgroup fields of
// cmd.SysProcAttr.
func Start(cmd *exec.Cmd, cgroup string) error {
	f, err := os.Open(filepath.Join(Root, cgroup))
	if err != nil {
		return crex.From(crex.Explain(err)).
			Description(descStart).
			Reason("the cgroup %s could not be opened", cgroup).
			Err()
	}
	defer f.Close()
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.UseCgroupFD = true
	cmd.SysProcAttr.CgroupFD = int(f.Fd())
	if err := cmd.Start(); err != nil {
		return crex.From(crex.Explain(err)).
			Description(descStart).
			Err()
	}
	return nil
}
