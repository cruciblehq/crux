// Package client is the agent, reached over HTTPS: the agent's client
// protocol that cruxd serves (package agent/server).
//
// [Dial] connects to cruxd, checks that it speaks [agent.Version], and returns
// an [agent.Agent] whose every method sends one request. An error code that
// cruxd answers with is turned back into the sentinel of package agent it
// stands for, so callers handle a remote agent as they would a local one.
//
// An agent that has not enrolled cannot be verified by TLS. [DialEnrollment]
// returns a [Client] that only enrolls it: [Client.Enroll] asks for its
// certificate request, and [Client.Certify] installs the certificate. What
// crux trusts and signs is decided by its caller.
package client
