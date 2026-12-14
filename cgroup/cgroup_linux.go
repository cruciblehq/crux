//go:build linux

package cgroup

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/file"
)

// Descriptions of errors from [Remove] and [Start].
const (
	descRemove = "cannot remove cgroup"
	descStart  = "cannot start a process in a cgroup"
)

// Creates cgroup, and the cgroups above it that are missing.
//
// Fails with [ErrInvalidCgroup] when cgroup is not valid ([Validate]).
func Create(cgroup string) error {
	if err := Validate(cgroup); err != nil {
		return crex.From(err).
			Description("cannot create cgroup").
			Err()
	}
	if err := os.MkdirAll(filepath.Join(Root, cgroup), file.DefaultDirMode); err != nil {
		return crex.From(crex.Explain(err)).
			Description("cannot create cgroup").
			Detail("cgroup", cgroup).
			Err()
	}
	return nil
}

// Removes cgroup and every cgroup below it. A missing cgroup is not an error,
// and a cgroup that still has processes cannot be removed.
//
// Fails with [ErrInvalidCgroup] when cgroup is not valid ([Validate]).
func Remove(cgroup string) error {
	if err := Validate(cgroup); err != nil {
		return crex.From(err).
			Description(descRemove).
			Err()
	}
	return removeDir(filepath.Join(Root, cgroup))
}

// Removes the cgroup directory dir from the bottom up, since a cgroup
// directory goes away with its interface files but not with child cgroups.
func removeDir(dir string) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return crex.From(crex.Explain(err)).
			Description(descRemove).
			Reason("the cgroup %s could not be read", dir).
			Err()
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if err := removeDir(filepath.Join(dir, e.Name())); err != nil {
			return err
		}
	}
	if err := os.Remove(dir); err != nil && !errors.Is(err, os.ErrNotExist) {
		return crex.From(crex.Explain(err)).
			Description(descRemove).
			Reason("the cgroup %s could not be removed", dir).
			Err()
	}
	return nil
}

// Starts cmd with its process in cgroup, which must exist.
//
// The kernel creates the process inside the cgroup (CLONE_INTO_CGROUP, Linux
// 5.7 and later), so it runs no code anywhere else. Sets the cgroup fields of
// cmd.SysProcAttr. Fails with [ErrInvalidCgroup] when cgroup is not valid
// ([Validate]).
func Start(cmd *exec.Cmd, cgroup string) error {
	if err := Validate(cgroup); err != nil {
		return crex.From(err).
			Description(descStart).
			Err()
	}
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
