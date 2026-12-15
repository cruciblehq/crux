// Package supervisor gives each worker on the instance a socket, where the
// worker protocol (package worker) is served, and supervises the server of
// each socket.
//
// An [Opener] opens a [Socket] for each worker: a directory on the instance
// with a socket in it, mounted into the worker's containers at
// [worker.SocketDir]. For each socket, the agent starts the worker's server,
// the program cruxw, in a cgroup below the cgroup of the worker, and starts
// it again when it exits. The agent sends the server the identity and the
// cgroup of the worker over a control connection, once (package worker/control),
// and the server serves the socket until the agent stops it or closes that
// connection, so it never outlives the agent. A request is answered only when
// the process that opened the connection is below the cgroup of the worker and
// outside the cgroup of the server, as the kernel reports it, so a process that
// reaches the socket of another worker is refused.
package supervisor
