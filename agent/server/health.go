package server

import (
	"log/slog"
	"net/http"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/httpx"
)

// Answers 204 when the agent can serve requests.
//
// Answers with [agent.ErrorCodeUnavailable] otherwise, and logs the failure
// for whoever runs the agent.
func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	if err := s.agent.Health(r.Context()); err != nil {
		failure := crex.From(err).
			Description("health check failed").
			Err()
		crex.LogError(slog.Default(), failure, httpx.RequestIDKey, w.Header().Get(httpx.HeaderRequestID))
		writeError(w, agent.ErrorCodeUnavailable, "the agent cannot reach containerd")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
