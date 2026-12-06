// Package workload serves the workload protocol (spec/workload) to the workers
// on the instance.
//
// A [Server] opens a [Socket] for each worker: a directory on the instance with
// a socket in it, mounted into the worker's containers at [workload.SocketDir].
// A request is answered only when the process that opened the connection is in
// the cgroup of the worker's current container, as the kernel reports it, so a
// process that reaches the socket of another worker is refused.
package workload
