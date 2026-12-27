// Package control defines the control connection between the agent and the
// server of a worker's socket.
//
// The server is the program cruxw. The agent runs one for each worker, to
// serve the worker's socket (package worker). Together they are the server
// side of the worker protocol, split across two processes, and this package
// is the contract between them.
//
// Two connections are involved, and this package names them apart. The
// worker's socket is the file the worker opens to talk to the agent, at
// [worker.SocketPath] in its containers. Workers send requests on it, and the
// server answers them. The control connection is a private connection between
// the agent and the server alone. It is not a file, no worker can reach it,
// and it carries no requests: the agent uses it to tell the server which
// worker it serves, and to stop it, and the server uses it to pass on what
// the worker reports.
//
// The agent starts the server in the cgroup named by [ServerCgroup], below the
// worker's cgroup. It hands the server three open files: the worker's socket,
// as file descriptor [ListenerFD], the server's end of a [Conn] connection, as
// file descriptor [ConnFD], and a socket connected to journald, as descriptor
// [JournalFD]. The server takes the first two with [Inherit], and the journal
// with [InheritJournal].
//
// The agent sends one message over the control connection: the server's
// [Assignment], which names the worker and its cgroup. The server then
// answers only the processes that the assignment admits ([Assignment.Admits]).
// The server sends a [Report] each time the worker reports its readiness,
// naming the cgroup of the process that made it, so the agent can tell which
// of the worker's containers the report is about.
//
// The agent stops the server with SIGTERM, which lets it finish the requests
// in progress, or by closing the control connection. The server exits when
// the control connection closes, so it never outlives the agent, and the
// agent kills the server when the server's end closes.
package control
