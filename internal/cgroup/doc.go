// Package cgroup lays out and manages the cgroups of the containers on the
// instance.
//
// The containers of each containerd namespace share a cgroup named after it.
// A blueprint has a cgroup for each slice below its namespace's. Each worker
// has a cgroup below its slice, which outlives its containers. Below the
// worker's cgroup, each container of the worker gets a cgroup named after it,
// and the companion that serves the worker's socket gets one named [companion].
// Cgroups are named by their path from the root of the cgroup v2 hierarchy,
// mounted at [Root].
package cgroup
