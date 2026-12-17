// Package containerd is the agent, implemented on containerd.
//
// [Agent] implements the Agent interface of the agent package. It stores images
// in containerd, named by their manifest's digest, creates and keeps containers
// containers from them, and creates, starts, and stops blueprints. It also
// removes what an earlier run left behind.
//
// The containers of each containerd namespace share a cgroup named after it.
// A blueprint has a cgroup for each slice below its namespace's. Each worker
// has a cgroup below its slice, which outlives its containers. Below the
// worker's cgroup, each container of the worker gets a cgroup named after
// it, and the server of the worker's socket gets the cgroup that package
// worker/control names.
package containerd
