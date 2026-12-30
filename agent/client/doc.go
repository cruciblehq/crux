// Package client is the agent's client-side protocol implementation.
//
// [Dial] connects to the agent, checks that it speaks [agent.Version], and
// returns an [agent.Agent] whose every method sends one request. An error code
// that the agent answers with is turned back into the sentinel of package agent
// it stands for, so callers handle a remote agent as they would a local one.
//
// [NewEnrollmentClient] returns a [Client] that only enrolls the client.
// [Client.Enroll] asks for its certificate request, and [Client.Certify]
// installs the certificate. What crux trusts and signs is decided by its
// caller. An agent that has not enrolled cannot be verified by TLS.
package client
