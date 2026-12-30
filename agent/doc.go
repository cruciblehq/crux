// Package agent defines the entity on each instance that manages it and how a
// client reaches it.
//
// An [Agent] keeps the instance's images and containers, and creates, starts,
// and stops the blueprints that run on it. The interface says what every
// agent does. cruxd implements it on the instance, and package agent/client
// implements it for a client, by sending each call to the agent.
//
// A client reaches the agent over HTTP/2 with mutual TLS on TCP. HTTP/2 is
// negotiated through TLS ALPN. The client sends a handshake before any other
// request and refuses an agent whose [Version] is not compatible. An agent
// serves only enrollment and certification until the client installs the
// agent certificate. Enrollment is a POST with no body that answers with an
// [EnrollResponse]. Certification is a POST of a [CertifyRequest] that
// answers 204 with no body.
//
// Requests follow REST. Paths hold the identity of what a request acts on and
// name five collections: leases, images, containers, blueprints, and bundles.
// The Pattern constants give the routes, and the Path functions build concrete
// paths. GET reads or lists, PUT creates a blueprint the client names, POST on
// a collection creates an entity the agent names, DELETE deletes, and actions
// such as start, stop, execute, and commit are POST on their entity's path. A
// create answers 201 with a Location header.
//
// Messages are encoded in [BodyFormat] with package codec. Every body carries
// a media type of the form application/vnd.crucible.agent.{name}.v0, named
// after the body. Messages add the suffix of [BodyFormat]. Archives and file
// trees are the whole body of their request or response and use their type.
//
// The response that creates a [Lease] is the lease, one JSON object followed
// by a newline, and stays open while the lease lasts. The agent deletes the
// lease when the client closes that response, once no request uses the lease.
//
// The response to an [ExecRequest] is a stream of [ExecResponse] messages,
// one JSON object per line (see [ExecWriter] and [ExecReader]). Each output
// message carries a chunk of process output on a named [Stream]. Names in
// angle brackets, such as [StreamStdout], are reserved for the agent. The
// stream ends with one terminal message: [ExecExit] with the exit code, or
// [ExecError] with an [Error].
//
// A request that fails answers with an [Error] body, of type [MediaTypeError].
// The [ErrorCode] classifies the failure and gives the status (see
// [ErrorCode.HTTPStatus]). A failure during the execution stream arrives
// instead as a terminal [ExecError] message, because the status is already sent.
package agent
