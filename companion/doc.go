// Package companion defines the companion protocol, through which a worker
// talks to the agent.
//
// The platform gives each worker a socket of its own at [SocketPath]. There it
// asks the agent who it is ([WorkerIdentity]), and tells the agent whether it
// can serve ([WorkerReadiness]). The platform also gives it names for its
// dependencies' ports ([NameDomain], [PortName]).
//
// The worker's companion answers on the socket for the agent. It identifies the
// worker behind a request by the socket the request arrived on and by the
// calling process's cgroup, which the kernel reports. Nothing a request says
// about its sender is trusted. The socket never leaves the instance, so
// requests use no TLS and no credentials. The agent steers the companion over
// a connection of their own (package companion/control). The companion is the
// program cruxw (package companion/server), and the agent's side of it is
// package companion/supervisor.
//
// Messages are encoded in [BodyFormat] with codec, and every body carries a
// media type of the form application/vnd.crucible.companion.{name}.v0 with the
// suffix of [BodyFormat]. A request that fails answers with an [Error] of type
// [MediaTypeError], whose [ErrorCode] gives the status ([ErrorCode.HTTPStatus]).
package companion
