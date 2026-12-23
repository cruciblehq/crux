package agent

import (
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/trust"
)

// Carries the agent's key and its proof of identity.
//
// The agent returns this from [PatternEnroll] while it is not enrolled. The
// enrollment request has no body. The agent serves its new key over TLS, and
// the client authenticates with its client certificate. Request is a
// certificate request signed by that same key, and Proof is bound to the TLS
// session. The client checks both before it signs.
type EnrollResponse struct {
	Request []byte      `codec:"request"` // DER encoded certificate request.
	Proof   trust.Proof `codec:"proof"`   // Evidence that the agent runs on the instance the client created.
}

// Checks the response.
//
// Request must not be empty, and Proof must be valid ([trust.Proof.Validate]).
// Fails with [ErrInvalidEnrollResponse].
func (r EnrollResponse) Validate() error {
	if len(r.Request) == 0 {
		return crex.Newf(ErrInvalidEnrollResponse, "the enroll response has no certificate request")
	}
	if err := r.Proof.Validate(); err != nil {
		return crex.Wrap(ErrInvalidEnrollResponse, err)
	}
	return nil
}
