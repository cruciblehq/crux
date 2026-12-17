// Package supervisor gives each worker on the instance a socket, where the
// worker protocol (package worker) is served, and supervises each socket's
// server.
//
// An [Opener] opens a [Socket] for each worker: a directory on the instance
// with a socket, mounted into the worker's containers at [worker.SocketDir].
// For each socket, the agent starts the worker's server, the program cruxw,
// in a cgroup below the worker's cgroup, and starts it again when it exits.
// The agent sends the server the worker's identity and cgroup over a control
// connection, once (package worker/control), and the server serves the socket
// until the agent stops it or closes that connection, so it never outlives the
// agent. A request is answered only when the process that opened the connection
// is below the worker's cgroup and outside the server's cgroup, as the kernel
// reports it, so a process that reaches another worker's socket is refused.
//
// Each server runs as a user and group of its own, with no supplementary
// groups, no capabilities, a network namespace of its own, so it reaches no
// network, and an IPC namespace of its own, so its IPC objects go with it. The
// agent assigns these IDs from 65536 up, one to each server, and frees them
// when the socket closes. [CheckIDs] checks that no user, group, or subordinate
// ID range of the instance reaches them. The server logs to journald through a
// socket the agent hands it. Before each start of a server and after each exit,
// the agent kills whatever is left in the server's cgroup and removes the
// cgroup, so each server starts in a cgroup that was never killed. When the
// server closes its end of the control connection, the agent kills it.
package supervisor
