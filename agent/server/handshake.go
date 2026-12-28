package server

import (
	"net/http"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/xhttp"
)

// Exchanges protocol versions and build identities with the client.
//
// The client sends its protocol version and its newest revocation list. The
// agent stores the list if it is newer and answers with its own version and
// build identity, so the client can refuse an incompatible agent. A revocation
// list the identity refuses is a bad request, and one that cannot be saved is
// an internal error.
func (s *Server) handshake(w http.ResponseWriter, r *http.Request) {
	var req agent.HandshakeRequest
	if err := xhttp.DecodeRequest(r, agent.MediaTypeHandshakeRequest, agent.BodyFormat, &req); err != nil {
		fail(w, r, err)
		return
	}
	if len(req.Revocations) > 0 {
		if err := s.identity.updateRevocationList(req.Revocations); err != nil {
			fail(w, r, err)
			return
		}
	}
	_ = xhttp.Write(w, agent.MediaTypeHandshakeResponse, agent.BodyFormat, http.StatusOK, agent.HandshakeResponse{
		Version: agent.Version,
		Build:   s.build.Version,
		Commit:  s.build.Commit,
	})
}
