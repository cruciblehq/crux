package agent

import "github.com/cruciblehq/crux/spec/trust"

// Carries the agent's key and its proof of identity.
//
// The agent returns this from [PatternEnroll] while it is not enrolled. The
// enrollment request has no body. The
// agent serves its new key over TLS, and the client authenticates with its
// client certificate. Request is a certificate request signed by that same
// key, and Proof is bound to the TLS session. The client checks both before
// it signs.
type EnrollResponse struct {
	Request []byte      `codec:"request"` // DER encoded certificate request.
	Proof   trust.Proof `codec:"proof"`   // Evidence that the agent runs on the instance the client created.
}
