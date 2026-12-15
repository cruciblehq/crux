package server

import (
	"net/http"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/xhttp"
)

// Imports the package archive in the request body.
//
// Answers 201 with the path of the archive in the Location header, built from
// the digest the agent keeps it under.
func (s *Server) importPackage(w http.ResponseWriter, r *http.Request) {
	if err := xhttp.CheckContentType(r.Header.Get(xhttp.HeaderContentType), agent.MediaTypePackageArchive.String()); err != nil {
		fail(w, err)
		return
	}
	digest, err := s.agent.ImportPackage(r.Context(), r.Body)
	if err != nil {
		fail(w, err)
		return
	}
	w.Header().Set(xhttp.HeaderLocation, agent.PackagePath(digest))
	w.WriteHeader(http.StatusCreated)
}
