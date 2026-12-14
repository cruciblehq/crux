// Package peer tells which process is at the other end of a Unix socket.
//
// The kernel records the process that opened a connection, so a server can
// learn who is calling without trusting anything the caller says. [Cgroup]
// returns the cgroup of that process, which places it in a container or a
// service. Only Linux reports peers this way; elsewhere every function fails
// with [ErrUnsupportedPlatform].
package peer
