package server

import (
	"net/http"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/xhttp"
)

// Imports the bundle in the request body.
//
// Answers 201 with the bundle's path in the Location header, built from
// the digest the agent keeps it under.
func (s *Server) importBundle(w http.ResponseWriter, r *http.Request) {
	if err := xhttp.CheckContentType(r.Header.Get(xhttp.HeaderContentType), agent.MediaTypeBundle.String()); err != nil {
		fail(w, r, err)
		return
	}
	digest, err := s.agent.ImportBundle(r.Context(), r.Body)
	if err != nil {
		fail(w, r, err)
		return
	}
	w.Header().Set(xhttp.HeaderLocation, agent.BundlePath(digest))
	w.WriteHeader(http.StatusCreated)
}
