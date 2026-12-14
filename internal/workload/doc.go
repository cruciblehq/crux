// Package workload serves the workload protocol (spec/workload) to the workers
// on the instance.
//
// A [Server] opens a [Socket] for each worker: a directory on the instance with
// a socket in it, mounted into the worker's containers at [workload.SocketDir].
// The agent starts a companion for each socket, a cruxd process that runs
// [RunCompanion] in a cgroup of its own below the cgroup of the worker. The
// agent sends the companion the identity and the cgroup of the worker over a
// channel, once, and the companion serves the socket until that channel
// closes, so it never outlives the agent. A request is answered only when the
// process that opened the connection is below the cgroup of the worker and
// outside the cgroup of the companion, as the kernel reports it, so a process
// that reaches the socket of another worker is refused.
package workload
