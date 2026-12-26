//go:build !windows

package xos

import (
	"errors"
	"os"
	"syscall"
)

// Acquires an exclusive file lock on f.
//
// Waits in the kernel until the lock is available, and calls again when a
// signal interrupts the wait.
func Lock(f *os.File) error {
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
		if !errors.Is(err, syscall.EINTR) {
			if err != nil {
				return fileError(err, "file %s could not be locked", f.Name())
			}
			return nil
		}
	}
}

// Releases the file lock on f.
func Unlock(f *os.File) error {
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_UN); err != nil {
		return fileError(err, "file %s could not be unlocked", f.Name())
	}
	return nil
}
