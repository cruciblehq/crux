// Package containerd is the agent, implemented on containerd.
//
// [Agent] implements the agent package's Agent interface. It stores images in
// containerd, named by their manifest's digest, creates and keeps containers
// containers from them, and creates, starts, and stops blueprints. It also
// prunes what an earlier run left behind.
//
// Each containerd namespace's containers share a cgroup named after it. A
// blueprint has a cgroup for each slice below its namespace's. Each worker has
// a cgroup below its slice, which outlives its containers. Below the worker's
// cgroup, each container of the worker gets a cgroup named after it, and the
// worker's companion gets the cgroup that package companion/control names.
package containerd
