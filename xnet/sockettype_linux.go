//go:build linux

package xnet

import "golang.org/x/sys/unix"

// Returns the kernel's number for the type, which is valid.
func (t SocketType) unixType() int {
	switch t {
	case SocketDatagram:
		return unix.SOCK_DGRAM
	case SocketSeqpacket:
		return unix.SOCK_SEQPACKET
	}
	return unix.SOCK_STREAM
}
