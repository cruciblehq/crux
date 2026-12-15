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
	"strings"
	"syscall"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/watch"
	"github.com/cruciblehq/crux/xos"
)

// Descriptions of errors from [Remove], [Start], and [Kill].
const (
	descRemove = "cannot remove cgroup"
	descStart  = "cannot start a process in a cgroup"
	descKill   = "cannot kill the processes of a cgroup"
)

// Interface files of a cgroup, in its directory.
const (
	killFile   = "cgroup.kill"   // Kills every process of the cgroup and those below it when [killValue] is written.
	eventsFile = "cgroup.events" // Events of the cgroup, one key and its value on each line.
)

// Value written to [killFile] to kill the processes of a cgroup.
const killValue = "1"

// Key of [eventsFile] that says whether the cgroup or one below it has a
// process. Its value is [emptyValue] when none has.
const populatedKey = "populated"

// Value of [populatedKey] when the cgroup and those below it have no process.
const emptyValue = "0"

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
// The kernel sends each of them SIGKILL ([killFile], Linux 5.14 and later),
// so none can escape by starting another process. A missing cgroup is not an
// error. Fails with [ErrInvalidCgroup] when cgroup is not valid ([Validate]).
//
// A killed cgroup must take no new process: some kernels, such as Linux 6.8,
// kill every process [Start] puts into it afterwards. Remove it and create it
// again first.
func Kill(ctx context.Context, cgroup string) error {
	if err := Validate(cgroup); err != nil {
		return crex.From(err).
			Description(descKill).
			Err()
	}
	if err := writeKill(cgroup); err != nil {
		return err
	}
	return awaitEmpty(ctx, cgroup)
}

// Writes [killValue] to the [killFile] of cgroup. A missing cgroup has nothing
// to kill.
func writeKill(cgroup string) error {
	dir := filepath.Join(Root, cgroup)
	f, err := os.OpenFile(filepath.Join(dir, killFile), os.O_WRONLY, 0)
	if errors.Is(err, os.ErrNotExist) {
		if _, statErr := os.Stat(dir); errors.Is(statErr, os.ErrNotExist) {
			return nil
		}
	}
	if err != nil {
		return crex.From(crex.Explain(err)).
			Description(descKill).
			Reason("the cgroup %s has no %s file that can be written", cgroup, crex.Safe(killFile)).
			Err()
	}
	_, err = f.WriteString(killValue)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return crex.From(crex.Explain(err)).
			Description(descKill).
			Detail("cgroup", cgroup).
			Err()
	}
	return nil
}

// Waits until cgroup and the cgroups below it have no process left, or ctx ends.
//
// The kernel reports a change to [eventsFile] whenever the cgroup becomes
// empty, so the file is read again only then. It is also read once after the
// watch starts, so a change before the watch is not missed.
func awaitEmpty(ctx context.Context, cgroup string) error {
	empty := make(chan struct{}, 1)
	w, err := watchEvents(cgroup, empty)
	if err != nil || w == nil {
		return err
	}
	defer w.Close()
	if err := checkEmpty(cgroup, empty); err != nil {
		return err
	}
	select {
	case <-empty:
		return nil
	case <-w.Done():
		return w.Err()
	case <-ctx.Done():
		return crex.From(ctx.Err()).
			Description(descKill).
			Reason("the processes of the cgroup %s did not exit in time", cgroup).
			Err()
	}
}

// Watches the [eventsFile] of cgroup, and checks after each change whether the
// cgroup is empty ([checkEmpty]). Returns no watcher when the cgroup is gone.
func watchEvents(cgroup string, empty chan<- struct{}) (*watch.Watcher, error) {
	w, err := watch.Watch(filepath.Join(Root, cgroup, eventsFile), func(*watch.Event) error {
		return checkEmpty(cgroup, empty)
	})
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, crex.From(crex.Explain(err)).
			Description(descKill).
			Reason("the events of the cgroup %s could not be watched", cgroup).
			Err()
	}
	return w, nil
}

// Sends on empty when cgroup has no process left, unless a send is pending.
func checkEmpty(cgroup string, empty chan<- struct{}) error {
	busy, err := populated(cgroup)
	if err != nil || busy {
		return err
	}
	select {
	case empty <- struct{}{}:
	default:
	}
	return nil
}

// Whether cgroup or a cgroup below it has a process, from the [populatedKey]
// of its [eventsFile]. A cgroup removed meanwhile has none.
func populated(cgroup string) (bool, error) {
	data, err := os.ReadFile(filepath.Join(Root, cgroup, eventsFile))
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
		if key, value, _ := strings.Cut(scanner.Text(), " "); key == populatedKey {
			return value != emptyValue, nil
		}
	}
	return false, crex.Fail(nil).
		Description(descKill).
		Reason("the events of the cgroup %s do not say whether it has processes", cgroup).
		Err()
}
