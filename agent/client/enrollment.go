package client

import (
	"context"
	"crypto/tls"
	"net/http"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/crex"
)

// Returns a client that enrolls the agent at addr, over TLS with cfg.
//
// TLS cannot verify an agent that has not enrolled, so cfg trusts it through
// the proof the agent sends with its certificate request instead, and no
// handshake is made. The client only enrolls: [Client.Enroll] and
// [Client.Certify].
func NewEnrollmentClient(addr string, cfg *tls.Config) *Client {
	return newClient(addr, cfg)
}

// Asks the agent for its certificate request, and returns it with the TLS
// session it arrived on, which the proof in it is bound to.
func (c *Client) Enroll(ctx context.Context) (agent.EnrollResponse, tls.ConnectionState, error) {
	resp, err := c.send(ctx, http.MethodPost, agent.EnrollPath(), message{})
	if err != nil {
		return agent.EnrollResponse{}, tls.ConnectionState{}, err
	}
	defer resp.Body.Close()
	var er agent.EnrollResponse
	if err := decodeResponse(resp, subject{}, http.StatusOK, agent.MediaTypeEnrollResponse, &er); err != nil {
		return agent.EnrollResponse{}, tls.ConnectionState{}, err
	}
	if resp.TLS == nil {
		return agent.EnrollResponse{}, tls.ConnectionState{}, crex.Newf(ErrAgent, "the enrollment response did not arrive over TLS")
	}
	return er, *resp.TLS, nil
}

// Sends the agent its certificate, DER encoded, to install.
func (c *Client) Certify(ctx context.Context, certificate []byte) error {
	req := agent.CertifyRequest{Certificate: certificate}
	return c.call(ctx, http.MethodPost, agent.CertifyPath(), subject{}, message{
		agent.MediaTypeCertifyRequest,
		req,
	}, http.StatusNoContent, message{})
}
