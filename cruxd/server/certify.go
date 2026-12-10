package server

import (
	"net/http"

	"github.com/cruciblehq/crux/spec/agent"
	"github.com/cruciblehq/crux/utils/httpx"
)

// Installs the agent certificate the client signed.
//
// Answers 204. A certificate the identity refuses is a bad request, and a
// certificate that cannot be saved is an internal error.
func (s *Server) certify(w http.ResponseWriter, r *http.Request) {
	var req agent.CertifyRequest
	if err := httpx.DecodeRequest(r, agent.MediaTypeCertifyRequest, agent.BodyFormat, &req); err != nil {
		fail(w, err)
		return
	}
	if err := s.identity.install(req.Certificate); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
