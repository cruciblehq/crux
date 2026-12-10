package crex

import (
	"context"
	"errors"
	"io/fs"
	"net"
	"syscall"
)

// What an error code of the operating system means.
type errnoMeaning struct {
	code      syscall.Errno // Error code.
	reason    string        // Why the call failed, in plain words.
	recovery  string        // What the reader can do, when it holds for any reader.
	transient bool          // Whether trying again may succeed.
	blame     Blame         // Who is at fault, when the code alone shows it.
}

// Recovery from a disk that has no space left.
const recoveryFreeSpace = "Free some space on the disk, then try again."

// Meanings of the error codes [Explain] knows, in the order they are checked.
var errnoMeanings = []errnoMeaning{
	{code: syscall.ENOSPC, reason: "the disk is full", recovery: recoveryFreeSpace},
	{code: syscall.EDQUOT, reason: "the disk quota is used up", recovery: recoveryFreeSpace},
	{code: syscall.EROFS, reason: "the file system is read only"},
	{code: syscall.EIO, reason: "the device failed to read or write", blame: BlameSystem},
	{code: syscall.EMFILE, reason: "the process has too many open files", transient: true},
	{code: syscall.ENFILE, reason: "the system has too many open files", transient: true},
	{code: syscall.EAGAIN, reason: "the resource is busy", transient: true},
	{code: syscall.EBUSY, reason: "the resource is busy", transient: true},
	{code: syscall.EINTR, reason: "the call was interrupted", transient: true},
	{code: syscall.ETIMEDOUT, reason: "the connection timed out", transient: true},
	{code: syscall.ECONNREFUSED, reason: "the connection was refused", transient: true},
	{code: syscall.ECONNRESET, reason: "the connection was reset", transient: true},
	{code: syscall.ECONNABORTED, reason: "the connection was aborted", transient: true},
	{code: syscall.ENETUNREACH, reason: "the network is unreachable", transient: true},
	{code: syscall.EHOSTUNREACH, reason: "the host is unreachable", transient: true},
	{code: syscall.EPIPE, reason: "the other end closed the connection"},
	{code: syscall.EADDRINUSE, reason: "the address is already in use", recovery: "Stop the program that uses the address, or use another address."},
}

// Wraps err, an error of the operating system, with what it means.
//
// Calls to the file system and the network fail with error codes such as ENOSPC
// or ECONNREFUSED. The returned error says why the call failed in plain words,
// what the reader can do when that holds for any reader, and whether trying
// again may succeed. In the rare cases where the code shows who is at fault,
// such as a device that fails, it also sets the blame. A disk may be full
// because of the program or because of anything else on it, so a full disk
// blames nobody. The returned error has no description, since only the caller
// knows what it was doing. An error that Explain cannot explain is returned
// unchanged, and a nil err returns nil.
func Explain(err error) error {
	if err == nil {
		return nil
	}
	b := explainErrno(err)
	if b == nil {
		b = explainOther(err)
	}
	if b == nil {
		return err
	}
	return b.build()
}

// Returns a builder that wraps err with what its error code means, or nil when
// [errnoMeanings] does not list the code.
func explainErrno(err error) *Builder {
	for _, m := range errnoMeanings {
		if !errors.Is(err, m.code) {
			continue
		}
		b := From(err).
			Reason(m.reason).
			Blame(m.blame)
		if m.recovery != "" {
			b.Recovery(m.recovery)
		}
		if m.transient {
			b.Transient()
		}
		return b
	}
	return nil
}

// Returns a builder that wraps err with why the call failed, for an error
// without a listed code: a file that is missing or already exists, a
// permission that was denied, a host name that does not resolve, or a call
// that ran out of time. Returns nil for any other error.
func explainOther(err error) *Builder {
	var dnsErr *net.DNSError
	var netErr net.Error
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return From(err).Reason("the file does not exist")
	case errors.Is(err, fs.ErrExist):
		return From(err).Reason("the file already exists")
	case errors.Is(err, fs.ErrPermission):
		return From(err).Reason("permission was denied")
	case errors.As(err, &dnsErr) && dnsErr.IsNotFound:
		return From(err).Reason("the host name %q does not exist", dnsErr.Name)
	case errors.As(err, &dnsErr):
		return From(err).
			Reason("the host name %q could not be resolved", dnsErr.Name).
			Transient()
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &netErr) && netErr.Timeout():
		return From(err).
			Reason("the call ran out of time").
			Transient()
	}
	return nil
}
