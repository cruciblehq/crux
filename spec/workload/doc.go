// Package workload defines the protocol between a worker and the agent on its
// instance.
//
// Every worker gets a socket of its own at [SocketPath], and talks to its agent
// through it with HTTP. The agent identifies the worker behind a request by the
// socket it arrived on and by the cgroup of the calling process, which the kernel
// reports. Nothing a request says about its sender is trusted. The socket never
// leaves the instance, so the protocol uses no TLS and no credentials.
//
// Messages are encoded in [BodyFormat] with codec, and every body carries a
// media type of the form application/vnd.crucible.workload.{name}.v0 with the
// suffix of [BodyFormat]. A request that fails answers with an [Error] of type
// [MediaTypeError], whose [ErrorCode] gives the status ([ErrorCode.HTTPStatus]).
package workload
