// Package agent defines the protocol for talking to an agent.
//
// An agent is the program that runs on each instance and acts for a client.
// It keeps images and containers, and starts and stops the blueprints the
// client creates on the instance. [Agent] describes what an agent offers. A
// server implements it directly, and a client implements it by sending each
// call over this protocol.
//
// The protocol is HTTP/2 over mTLS on TCP (see package trust). HTTP/2 is
// negotiated through TLS ALPN. The client sends a handshake before any other
// request and refuses an agent whose [Version] is not compatible. The agent
// on a new instance serves only enrollment and certification until the client
// installs the agent certificate. Enrollment is a POST with no body that
// answers an [EnrollResponse]. Certification is a POST of a [CertifyRequest]
// that answers 204 with no body.
//
// The protocol is REST. Paths hold the identity of what a request acts on and
// name five collections: leases, images, containers, blueprints, and bundles.
// The Pattern constants give the routes, and the Path functions build concrete
// paths. GET reads or lists, PUT creates a blueprint the client names, POST on
// a collection creates an entity the agent names, DELETE removes, and actions
// such as start, stop, execute, and commit are POST on their entity's path. A
// create answers 201 with a Location header.
//
// Messages are encoded in [BodyFormat] with package codec. Every body carries
// a media type of the form application/vnd.crucible.agent.{name}.v0, named
// after the body. Messages add the suffix of [BodyFormat]. Archives and file
// trees are the whole body of their request or response and use their type
// as is.
//
// The response that creates a [Lease] is the lease, one JSON object followed
// by a newline, and stays open while the lease lasts. The agent removes the
// lease when the client closes that response, once no request uses the lease.
//
// The response to an [ExecRequest] is a stream of [ExecResponse] messages,
// one JSON object per line (see [ExecWriter] and [ExecReader]). Each output
// message carries a chunk of process output on a named [Stream]. Names in
// angle brackets, such as [StreamStdout], are reserved by the protocol. The
// stream ends with one terminal message: [ExecExit] with the exit code, or
// [ExecError] with an [Error].
//
// A request that fails answers with an [Error] body of type [MediaTypeError].
// Its [ErrorCode] classifies the failure and gives the status (see
// [ErrorCode.HTTPStatus]). A failure during the execution stream arrives
// instead as a terminal [ExecError] message, because the status is already sent.
package agent
