package server

import (
	"crypto/tls"
	"fmt"
	"net/http"
	"sync"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/xhttp"
)

// HTTP handler serving the agent protocol.
//
// Until the agent is enrolled, only enrollment and certification are served.
// After that, every other route goes to the agent, and build is reported
// during the handshake.
type Server struct {
	mux             *http.ServeMux // Routes requests to their handlers.
	agent           agent.Agent    // Agent that handles images, containers, blueprints, and bundles.
	identity        *Identity      // Agent identity enrolled through the server.
	build           Build          // Build identity reported during the handshake.
	stopHolding     chan struct{}  // Closed to make every request that holds a lease end, which ends the lease.
	stopHoldingOnce sync.Once      // Closes stopHolding only once.
}

// Creates a server for the agent protocol backed by a.
//
// a backs the routes of leases, images, containers, blueprints, and bundles,
// and identity backs enrollment, certification, and the handshake. Both must
// be non-nil. build is reported during the handshake.
func New(a agent.Agent, identity *Identity, build Build) *Server {
	s := &Server{
		mux:         http.NewServeMux(),
		agent:       a,
		identity:    identity,
		build:       build,
		stopHolding: make(chan struct{}),
	}

	s.handle(http.MethodGet, agent.PatternHealth, s.health)
	s.handle(http.MethodPost, agent.PatternHandshake, s.handshake)
	s.handle(http.MethodPost, agent.PatternEnroll, s.enroll)
	s.handle(http.MethodPost, agent.PatternCertify, s.certify)

	s.handle(http.MethodPost, agent.PatternLeaseList, s.createLease)
	s.handle(http.MethodDelete, agent.PatternLease, s.removeLease)
	s.handle(http.MethodPost, agent.PatternLeaseImageList, s.importImage)
	s.handle(http.MethodPost, agent.PatternLeaseContainerList, s.createContainer)

	s.handle(http.MethodGet, agent.PatternImageArchive, s.exportImage)
	s.handle(http.MethodGet, agent.PatternImageFiles, s.exportImageFiles)
	s.handle(http.MethodGet, agent.PatternImageConfig, s.readImageConfig)

	s.handle(http.MethodPost, agent.PatternContainerStart, s.startContainer)
	s.handle(http.MethodPost, agent.PatternContainerStop, s.stopContainer)
	s.handle(http.MethodPost, agent.PatternContainerExec, s.execContainer)
	s.handle(http.MethodPost, agent.PatternContainerFiles, s.importContainerFiles)
	s.handle(http.MethodGet, agent.PatternContainerImageConfig, s.readContainerImageConfig)
	s.handle(http.MethodPatch, agent.PatternContainerImageConfig, s.updateContainerImageConfig)
	s.handle(http.MethodPost, agent.PatternContainerCommit, s.commitContainer)
	s.handle(http.MethodDelete, agent.PatternContainer, s.removeContainer)

	s.handle(http.MethodGet, agent.PatternBlueprintList, s.listBlueprints)
	s.handle(http.MethodPut, agent.PatternBlueprint, s.createBlueprint)
	s.handle(http.MethodGet, agent.PatternBlueprint, s.readBlueprint)
	s.handle(http.MethodPost, agent.PatternBlueprintStart, s.startBlueprint)
	s.handle(http.MethodPost, agent.PatternBlueprintStop, s.stopBlueprint)
	s.handle(http.MethodDelete, agent.PatternBlueprint, s.removeBlueprint)

	s.handle(http.MethodPost, agent.PatternBundleList, s.importBundle)

	s.mux.HandleFunc("/", s.endpointNotFound)

	return s
}

// Answers unmatched requests with [agent.ErrorCodeEndpointNotFound], so every
// answer of the agent is an [agent.Error].
func (s *Server) endpointNotFound(w http.ResponseWriter, r *http.Request) {
	fail(w, crex.Newf(agent.ErrEndpointNotFound, "the agent does not serve %s %s", r.Method, r.URL.Path))
}

// Routes requests with method on pattern to handler.
func (s *Server) handle(method, pattern string, handler http.HandlerFunc) {
	s.mux.HandleFunc(fmt.Sprintf("%s %s", method, pattern), handler)
}

// Returns the TLS configuration the server must be served with.
//
// The agent presents its identity's certificate, and accepts clients whose
// certificates chain to its root and are not revoked.
func (s *Server) TLSConfig() *tls.Config {
	return s.identity.tlsConfig()
}

// Ends every request that holds a lease, which ends the leases.
//
// Those requests last as long as their leases, so a graceful shutdown of the
// HTTP server would wait for them. Call it when the shutdown starts
// ([http.Server.RegisterOnShutdown]).
func (s *Server) EndAllLeases() {
	s.stopHoldingOnce.Do(func() {
		close(s.stopHolding)
	})
}

// Serves an HTTP request: gives it an identifier, turns a panic of its handler
// into a failure, and routes it ([Server.route]).
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	xhttp.WithRequestID(xhttp.Recover(http.HandlerFunc(s.route), func(w http.ResponseWriter, _ *http.Request, err error) {
		fail(w, err)
	})).ServeHTTP(w, r)
}

// Routes an HTTP request to the matching handler.
//
// Before enrollment, every route except enrollment and certification answers
// with [agent.ErrorCodeAgentNotEnrolled]. After enrollment, those two answer
// with [agent.ErrorCodeAgentEnrolled].
func (s *Server) route(w http.ResponseWriter, r *http.Request) {
	enrolled := s.identity.Enrolled()
	switch {
	case !enrolled && !enrollmentPath(r.URL.Path):
		writeError(w, agent.ErrorCodeAgentNotEnrolled, "agent is not enrolled")
	case enrolled && enrollmentPath(r.URL.Path):
		writeError(w, agent.ErrorCodeAgentEnrolled, "agent is already enrolled")
	default:
		s.mux.ServeHTTP(w, r)
	}
}

// Whether path is served before the agent is enrolled.
func enrollmentPath(path string) bool {
	return path == agent.PatternEnroll || path == agent.PatternCertify
}
