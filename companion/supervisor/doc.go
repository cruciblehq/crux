// Package supervisor gives each worker on the instance a socket, where the
// companion protocol (package companion) is served, and supervises each
// socket's companion.
//
// A [Connector] opens a [Socket] for each worker: a directory on the instance
// with a socket, mounted into the worker's containers at [companion.SocketDir].
// For each socket, the agent starts the worker's companion, the program cruxw,
// in a cgroup below the worker's cgroup, and starts it again when it exits.
// The agent sends the companion the worker's identity and cgroup over a control
// connection, once (package companion/control), and the companion serves the
// socket until the agent stops it or closes that connection, so it never
// outlives the agent. A request is answered only when the process that opened
// the connection is below the worker's cgroup and outside the companion's
// cgroup, as the kernel reports it, so a process that reaches another worker's
// socket is refused.
//
// Each companion runs as a user and group of its own, with no other groups, no
// capabilities, a network namespace of its own, so it reaches no network, and
// an IPC namespace of its own, so its IPC objects go with it. Its UTS namespace
// is its own too. The agent gives each companion its ID, which no process of
// any container can become. The companion logs to journald through a socket the
// agent hands it. Before each start of a companion and after each exit, the
// agent kills whatever is left in the companion's cgroup and deletes the
// cgroup, so each companion starts in a cgroup that was never killed. When the
// companion closes its end of the control connection, the agent kills it.
package supervisor
