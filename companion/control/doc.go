// Package control defines the control connection between the agent and a
// worker's companion.
//
// A companion is implemented by cruxw. The agent runs one for each worker,
// to serve the worker's socket (package companion). Together they are the
// companion protocol's server side, split across two processes, and this
// package is the contract between them.
//
// The worker's socket is a file opened by the worker to talk to the agent, at
// [companion.SocketPath] in its containers. Workers send requests on it, and
// the companion answers them. The control connection is a private connection
// between the agent and the companion alone. It is not a file, no worker can
// reach it, and it carries no requests: the agent uses it to tell the companion
// which worker it serves, and to stop it, and the companion uses it to pass on
// what the worker reports.
//
// The agent starts the companion in the cgroup named by [CompanionCgroup],
// below the worker's cgroup. It hands the companion three open files: the
// socket, as file descriptor [ListenerFD], the companion's end of a [Conn]
// connection, as file descriptor [ConnFD], and a socket connected to journald,
// as descriptor [JournalFD]. The companion takes the first two with [Inherit],
// and the journal with [InheritJournal].
//
// The agent sends the companion's [Assignment] first, which names the worker
// and its cgroup. The companion answers only the processes that the assignment
// admits ([Assignment.Admits]). Each time the worker's container starts, the
// agent then sends the worker's [Names], with two sockets attached: the
// datagram and stream sockets of the worker's DNS server, which the agent opens
// in the container's network namespace. The companion answers the worker's DNS
// queries on them, from those names alone, until the next ones arrive. The
// companion sends a [Report] each time the worker reports its readiness, naming
// the cgroup of the process that made it, so the agent can tell which of the
// worker's containers the report is about.
//
// The agent stops the companion with SIGTERM, which lets it finish the requests
// in progress, or by closing the control connection. The companion exits when
// the control connection closes, so it never outlives the agent, and the
// agent kills the companion when the companion's end closes.
package control
