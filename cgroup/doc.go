// Package cgroup creates, kills, and removes cgroups, starts processes in them,
// and tells which cgroup the process at the other end of a Unix socket is in.
//
// Cgroups are named by their path from the root of the cgroup v2 hierarchy,
// mounted at [Root], such as "/app/worker". A name must be a clean absolute
// path below the root cgroup ([Validate]), so no operation reaches outside
// [Root]. The kernel records the process that opened a connection, so a
// server can learn the cgroup of its caller with [Peer] without trusting
// anything the caller says. Only Linux has cgroups. On other systems every
// operation fails with [ErrUnsupportedPlatform].
package cgroup
