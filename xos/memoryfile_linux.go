//go:build linux

package xos

import (
	"os"

	"golang.org/x/sys/unix"

	"github.com/cruciblehq/crux/crex"
)

// Seals that keep a memory file from ever changing again.
const fullSeals = unix.F_SEAL_SHRINK | unix.F_SEAL_GROW | unix.F_SEAL_WRITE | unix.F_SEAL_SEAL

// Returns a file in memory that holds p and can no longer change, named name.
//
// The file lives only in memory, and is sealed so that no process that gets
// it, such as one it is sent to over a socket, can grow, shrink, or write to
// it, or remove the seals. The receiver can then read it without copying it
// first. The file is closed on exec, and its offset is at its end. The caller
// closes it.
func SealedMemoryFile(name string, p []byte) (*os.File, error) {
	fd, err := unix.MemfdCreate(name, unix.MFD_CLOEXEC|unix.MFD_ALLOW_SEALING)
	if err != nil {
		return nil, crex.From(crex.Explain(err)).
			Reason("memory file %s could not be created", name).
			Err()
	}
	f := os.NewFile(uintptr(fd), name)
	if _, err := f.Write(p); err != nil {
		_ = f.Close()
		return nil, crex.From(crex.Explain(err)).
			Reason("memory file %s could not be written", name).
			Err()
	}
	if _, err := unix.FcntlInt(f.Fd(), unix.F_ADD_SEALS, fullSeals); err != nil {
		_ = f.Close()
		return nil, crex.From(crex.Explain(err)).
			Reason("memory file %s could not be sealed", name).
			Err()
	}
	return f, nil
}
