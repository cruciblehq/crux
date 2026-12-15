//go:build linux

package cgroup

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/xos"
)

// Descriptions of errors from [Remove], [Start], and [Kill].
const (
	descRemove = "cannot remove cgroup"
	descStart  = "cannot start a process in a cgroup"
	descKill   = "cannot kill the processes of a cgroup"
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
	if err := os.MkdirAll(filepath.Join(Root, cgroup), xos.DefaultDirMode); err != nil {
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

// Removes the cgroup directory dir from the bottom up, since a cgroup directory
// goes away with its interface files but not with child cgroups.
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

// Kills every process in cgroup and in the cgroups below it, and waits until
// they have exited or ctx ends.
//
// The kernel sends each of them SIGKILL (cgroup.kill, Linux 5.14 and later),
// so none can escape by starting another process. A missing cgroup is not an
// error. Fails with [ErrInvalidCgroup] when cgroup is not valid ([Validate]).
func Kill(ctx context.Context, cgroup string) error {
	if err := Validate(cgroup); err != nil {
		return crex.From(err).
			Description(descKill).
			Err()
	}
	dir := filepath.Join(Root, cgroup)
	f, err := os.OpenFile(filepath.Join(dir, "cgroup.kill"), os.O_WRONLY, 0)
	if errors.Is(err, os.ErrNotExist) {
		if _, statErr := os.Stat(dir); errors.Is(statErr, os.ErrNotExist) {
			return nil
		}
	}
	if err != nil {
		return crex.From(crex.Explain(err)).
			Description(descKill).
			Reason("the cgroup %s has no cgroup.kill file that can be written", cgroup).
			Err()
	}
	_, err = f.WriteString("1")
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return crex.From(crex.Explain(err)).
			Description(descKill).
			Detail("cgroup", cgroup).
			Err()
	}
	return awaitEmpty(ctx, cgroup)
}

// Waits until cgroup and the cgroups below it have no process left, or ctx ends.
//
// The kernel marks cgroup.events modified whenever populated changes, so the
// file is read again only after such an event. It is read once after the watch
// is set, so a change before it is not missed.
func awaitEmpty(ctx context.Context, cgroup string) error {
	events := filepath.Join(Root, cgroup, "cgroup.events")
	fd, err := unix.InotifyInit1(unix.IN_CLOEXEC | unix.IN_NONBLOCK)
	if err != nil {
		return crex.From(crex.Explain(err)).
			Description(descKill).
			Reason("the events of the cgroup %s could not be watched", cgroup).
			Err()
	}
	// A descriptor that does not block goes to the runtime's poller, so a
	// deadline can end a read.
	watch := os.NewFile(uintptr(fd), "inotify")
	defer watch.Close()
	if _, err := unix.InotifyAddWatch(fd, events, unix.IN_MODIFY); err != nil {
		if errors.Is(err, unix.ENOENT) {
			return nil
		}
		return crex.From(crex.Explain(err)).
			Description(descKill).
			Reason("the events of the cgroup %s could not be watched", cgroup).
			Err()
	}
	stop := context.AfterFunc(ctx, func() {
		_ = watch.SetReadDeadline(time.Now())
	})
	defer stop()

	buf := make([]byte, unix.SizeofInotifyEvent+unix.NAME_MAX+1)
	for {
		busy, err := populated(cgroup)
		if err != nil || !busy {
			return err
		}
		if _, err := watch.Read(buf); err != nil {
			return awaitError(ctx, cgroup, err)
		}
	}
}

// Returns the error of a read of the watch on the events of cgroup that failed,
// or that ctx ended.
func awaitError(ctx context.Context, cgroup string, err error) error {
	if ctx.Err() != nil {
		return crex.From(ctx.Err()).
			Description(descKill).
			Reason("the processes of the cgroup %s did not exit in time", cgroup).
			Err()
	}
	return crex.From(crex.Explain(err)).
		Description(descKill).
		Reason("the events of the cgroup %s could not be read", cgroup).
		Err()
}

// Whether cgroup or a cgroup below it has a process, from the populated key
// of its cgroup.events file. A cgroup removed meanwhile has none.
func populated(cgroup string) (bool, error) {
	data, err := os.ReadFile(filepath.Join(Root, cgroup, "cgroup.events"))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, crex.From(crex.Explain(err)).
			Description(descKill).
			Reason("the events of the cgroup %s could not be read", cgroup).
			Err()
	}
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		if value, ok := bytes.CutPrefix(scanner.Bytes(), []byte("populated ")); ok {
			return string(value) != "0", nil
		}
	}
	return false, crex.Fail(nil).
		Description(descKill).
		Reason("the events of the cgroup %s do not say whether it has processes", cgroup).
		Err()
}
