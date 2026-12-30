// Package server is a worker's companion, which serves the companion protocol
// on the worker's socket.
//
// The program cruxw runs it. Each worker has a companion of its own, which
// runs beside the worker's containers, outside them. It serves the companion
// protocol (package companion) on the worker's socket, and answers the worker's
// DNS queries. The agent assigns the companion its worker over their control
// connection (package companion/control), and the companion serves the worker
// until the agent closes that connection. A request is answered only when the
// process that opened the connection is in a container of the worker, as the
// kernel reports its cgroup ([control.Assignment.Admits]), so a process that
// reaches another worker's socket is refused.
package server
