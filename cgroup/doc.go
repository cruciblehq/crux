// Package cgroup creates and removes cgroups, and starts processes in them.
//
// Cgroups are named by their path from the root of the cgroup v2 hierarchy,
// mounted at [Root], such as "/app/worker". A name must be a clean absolute
// path below the root cgroup ([Validate]), so no operation reaches outside
// [Root]. Only Linux has cgroups. On other systems every operation fails with
// [ErrUnsupportedPlatform].
package cgroup
