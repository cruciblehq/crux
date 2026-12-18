//go:build linux

package netns

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"

	"golang.org/x/sys/unix"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/xos"
)

// Descriptions of errors from [ResetDir], [Create], [EnableLoopback],
// [WriteSysctl], and [Remove].
const (
	descReset          = "cannot reset the directory of network namespaces"
	descCreate         = "cannot create a network namespace"
	descEnableLoopback = "cannot bring loopback up in a network namespace"
	descWriteSysctl    = "cannot change a setting of a network namespace"
	descRemove         = "cannot remove a network namespace"
)

// File of the calling thread that refers to its network namespace.
const threadNamespace = "/proc/thread-self/ns/net"

// Directory of the kernel's settings. The settings below its net directory
// are those of the calling thread's network namespace.
const sysctlDir = "/proc/sys"

// Name of the loopback interface, which every network namespace has.
const loopback = "lo"

// Makes dir an empty directory of network namespaces: creates it if it is
// missing, makes it a shared mount point, and removes every namespace in it.
func ResetDir(dir string) error {
	if err := shareDir(dir); err != nil {
		return err
	}
	return RemoveAll(dir)
}

// Creates dir if it is missing, reachable only by the current user, and makes
// it a mount point with shared propagation.
//
// A mount namespace made from the instance's copies every mount in dir. With
// shared propagation, unmounting a namespace in dir unmounts those copies too,
// so a removed namespace is not kept alive by a container's copy. Sharing a
// directory again does nothing more.
func shareDir(dir string) error {
	if err := os.MkdirAll(dir, xos.OwnerDirMode); err != nil {
		return crex.From(crex.Explain(err)).
			Description(descReset).
			Detail("dir", dir).
			Err()
	}
	err := unix.Mount("", dir, "", unix.MS_SHARED|unix.MS_REC, "")
	if errors.Is(err, unix.EINVAL) {
		err = shareSelf(dir)
	}
	if err != nil {
		return crex.From(crex.Explain(err)).
			Description(descReset).
			Reason("%s could not be made a shared mount", dir).
			Err()
	}
	return nil
}

// Mounts dir, which is not a mount point, onto itself, and makes that mount
// shared in a peer group of its own.
//
// A bind mount joins the peer group of the mount it is made in, such as /run,
// which systemd makes shared. Each namespace mounted in dir would then appear
// twice, once in dir and once below that mount. Making the mount private first
// takes it out of that group, so sharing it starts a new one.
func shareSelf(dir string) error {
	if err := unix.Mount(dir, dir, "", unix.MS_BIND|unix.MS_REC, ""); err != nil {
		return err
	}
	if err := unix.Mount("", dir, "", unix.MS_PRIVATE|unix.MS_REC, ""); err != nil {
		return err
	}
	return unix.Mount("", dir, "", unix.MS_SHARED|unix.MS_REC, "")
}

// Creates a network namespace, held by a bind mount at path, a file that must
// not exist, with loopback down.
//
// The namespace is created on a thread of its own ([onThread]), so no other
// code runs in it. Nothing is left at path when creating fails.
func Create(path string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDONLY, 0o444)
	if err != nil {
		return crex.From(crex.Explain(err)).
			Description(descCreate).
			Reason("the file %s could not be created", path).
			Err()
	}
	if err := f.Close(); err != nil {
		return crex.From(crex.Explain(err)).
			Description(descCreate).
			Detail("path", path).
			Err()
	}
	err = onThread(descCreate, func() error {
		return enter(path)
	})
	if err != nil {
		_ = os.Remove(path)
		return err
	}
	return nil
}

// Brings loopback up in the network namespace mounted at path.
func EnableLoopback(path string) error {
	return onThread(descEnableLoopback, func() error {
		if err := join(descEnableLoopback, path); err != nil {
			return err
		}
		return upLoopback()
	})
}

// Writes value to the setting name of the network namespace mounted at path.
//
// name is the setting's path below /proc/sys, such as
// "net/ipv4/ip_unprivileged_port_start".
func WriteSysctl(path, name, value string) error {
	return onThread(descWriteSysctl, func() error {
		if err := join(descWriteSysctl, path); err != nil {
			return err
		}
		return writeSysctl(name, value)
	})
}

// Writes value to the setting name of the calling thread's network namespace.
func writeSysctl(name, value string) error {
	if err := os.WriteFile(filepath.Join(sysctlDir, name), []byte(value), 0); err != nil {
		return crex.From(crex.Explain(err)).
			Description(descWriteSysctl).
			Reason("the setting %s could not be written", name).
			Err()
	}
	return nil
}

// Runs fn on a thread locked to a goroutine of its own, then moves the thread
// back to its own network namespace, whichever namespace fn moved it into.
//
// Unlocks the thread only when it is back in its own namespace. A thread that
// cannot move back stays locked, so no other goroutine runs on it once this
// one ends. Failures are described with desc.
func onThread(desc string, fn func() error) error {
	errs := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		errs <- returning(desc, fn)
	}()
	return <-errs
}

// Runs fn on the calling thread, which must be locked, and moves the thread
// back to its own namespace, as [onThread] describes.
func returning(desc string, fn func() error) error {
	own, err := unix.Open(threadNamespace, unix.O_RDONLY|unix.O_CLOEXEC, 0)
	if err != nil {
		return crex.From(crex.Explain(err)).
			Description(desc).
			Reason("the thread's namespace could not be opened").
			Err()
	}
	defer unix.Close(own)
	err = fn()
	if backErr := unix.Setns(own, unix.CLONE_NEWNET); backErr != nil {
		backErr = crex.From(crex.Explain(backErr)).
			Description(desc).
			Reason("the thread could not move back to its own namespace").
			Err()
		return errors.Join(err, backErr)
	}
	runtime.UnlockOSThread()
	return err
}

// Moves the calling thread into the network namespace mounted at path, and
// describes its failures with desc.
func join(desc, path string) error {
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_CLOEXEC, 0)
	if err != nil {
		return crex.From(crex.Explain(err)).
			Description(desc).
			Reason("the namespace at %s could not be opened", path).
			Err()
	}
	defer unix.Close(fd)
	if err := unix.Setns(fd, unix.CLONE_NEWNET); err != nil {
		return crex.From(crex.Explain(err)).
			Description(desc).
			Reason("the namespace at %s could not be joined", path).
			Err()
	}
	return nil
}

// Moves the calling thread into a new network namespace, and mounts the
// namespace at path.
func enter(path string) error {
	if err := unix.Unshare(unix.CLONE_NEWNET); err != nil {
		return crex.From(crex.Explain(err)).
			Description(descCreate).
			Reason("the namespace could not be created").
			Err()
	}
	if err := unix.Mount(threadNamespace, path, "", unix.MS_BIND, ""); err != nil {
		return crex.From(crex.Explain(err)).
			Description(descCreate).
			Reason("the namespace could not be mounted at %s", path).
			Err()
	}
	return nil
}

// Brings the loopback interface of the calling thread's network namespace up.
func upLoopback() error {
	fd, err := unix.Socket(unix.AF_INET6, unix.SOCK_DGRAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return loopbackError(err)
	}
	defer unix.Close(fd)
	ifr, err := unix.NewIfreq(loopback)
	if err != nil {
		return loopbackError(err)
	}
	if err := unix.IoctlIfreq(fd, unix.SIOCGIFFLAGS, ifr); err != nil {
		return loopbackError(err)
	}
	ifr.SetUint16(ifr.Uint16() | unix.IFF_UP)
	if err := unix.IoctlIfreq(fd, unix.SIOCSIFFLAGS, ifr); err != nil {
		return loopbackError(err)
	}
	return nil
}

// Returns the error of bringing loopback up that failed with err.
func loopbackError(err error) error {
	return crex.From(crex.Explain(err)).
		Description(descEnableLoopback).
		Reason("loopback could not be brought up").
		Err()
}

// Removes the network namespace mounted at path.
//
// The kernel frees the namespace once no process runs in it. A path with
// nothing mounted, or with no file, is not an error.
func Remove(path string) error {
	err := unix.Unmount(path, unix.MNT_DETACH)
	if err != nil && !errors.Is(err, unix.EINVAL) && !errors.Is(err, unix.ENOENT) {
		return crex.From(crex.Explain(err)).
			Description(descRemove).
			Reason("the namespace at %s could not be unmounted", path).
			Err()
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return crex.From(crex.Explain(err)).
			Description(descRemove).
			Reason("the file %s could not be removed", path).
			Err()
	}
	return nil
}

// Removes every network namespace in dir, as [Remove] does.
func RemoveAll(dir string) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return crex.From(crex.Explain(err)).
			Description(descRemove).
			Reason("the directory %s could not be read", dir).
			Err()
	}
	var errs []error
	for _, e := range entries {
		errs = append(errs, Remove(filepath.Join(dir, e.Name())))
	}
	return errors.Join(errs...)
}
