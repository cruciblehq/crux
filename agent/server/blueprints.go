package server

import (
	"fmt"
	"net/http"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/manifest/bundle"
	"github.com/cruciblehq/crux/xhttp"
)

// Answers with the blueprints on the instance.
func (s *Server) listBlueprints(w http.ResponseWriter, r *http.Request) {
	ids, err := s.agent.ListBlueprints(r.Context())
	if err != nil {
		fail(w, r, err)
		return
	}
	_ = xhttp.Write(w, agent.MediaTypeBlueprintList, agent.BodyFormat, http.StatusOK, agent.BlueprintList{Blueprints: ids})
}

// Creates the blueprint the request path names from the description in the
// body, without starting it.
//
// Answers 201 with the blueprint's path in the Location header.
func (s *Server) createBlueprint(w http.ResponseWriter, r *http.Request) {
	id, err := blueprintID(r)
	if err != nil {
		fail(w, r, err)
		return
	}
	var info agent.BlueprintInfo
	if err := xhttp.DecodeRequest(r, agent.MediaTypeBlueprintInfo, agent.BodyFormat, &info); err != nil {
		fail(w, r, err)
		return
	}
	if err := s.agent.CreateBlueprint(r.Context(), id, info); err != nil {
		fail(w, r, err)
		return
	}
	w.Header().Set(xhttp.HeaderLocation, agent.BlueprintPath(id))
	w.WriteHeader(http.StatusCreated)
}

// Answers with the blueprint's state.
func (s *Server) readBlueprint(w http.ResponseWriter, r *http.Request) {
	id, err := blueprintID(r)
	if err != nil {
		fail(w, r, err)
		return
	}
	b, err := s.agent.ReadBlueprint(r.Context(), id)
	if err != nil {
		fail(w, r, err)
		return
	}
	_ = xhttp.Write(w, agent.MediaTypeBlueprint, agent.BodyFormat, http.StatusOK, b)
}

// Starts the blueprint.
func (s *Server) startBlueprint(w http.ResponseWriter, r *http.Request) {
	id, err := blueprintID(r)
	if err != nil {
		fail(w, r, err)
		return
	}
	if err := s.agent.StartBlueprint(r.Context(), id); err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Stops the blueprint's workers.
func (s *Server) stopBlueprint(w http.ResponseWriter, r *http.Request) {
	id, err := blueprintID(r)
	if err != nil {
		fail(w, r, err)
		return
	}
	if err := s.agent.StopBlueprint(r.Context(), id); err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Deletes the blueprint from the instance.
func (s *Server) deleteBlueprint(w http.ResponseWriter, r *http.Request) {
	id, err := blueprintID(r)
	if err != nil {
		fail(w, r, err)
		return
	}
	if err := s.agent.DeleteBlueprint(r.Context(), id); err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Returns the identity of the blueprint the request path names.
//
// Fails with [bundle.ErrInvalidBlueprintID] when the namespace, resource, and
// version do not form a valid identity.
func blueprintID(r *http.Request) (bundle.BlueprintID, error) {
	id := bundle.BlueprintID{
		Name:    fmt.Sprintf("%s/%s", r.PathValue(agent.ParamNamespace), r.PathValue(agent.ParamResource)),
		Version: r.PathValue(agent.ParamVersion),
	}
	if err := id.Validate(); err != nil {
		return bundle.BlueprintID{}, err
	}
	return id, nil
}
