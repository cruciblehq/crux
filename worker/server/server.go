package server

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/cruciblehq/crux/cgroup"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/worker"
	"github.com/cruciblehq/crux/worker/control"
	"github.com/cruciblehq/crux/xhttp"
)

// Description of errors from [Serve].
const descServe = "cannot serve a worker's socket"

// Messages of the errors the server answers with.
const (
	msgNotIdentified    = "the calling process is not the worker of this socket"
	msgEndpointNotFound = "the agent does not serve this request"
	msgInvalidReadiness = "the request body is not a readiness report"
	msgInternal         = "the agent failed while handling the request"
)

// Key of the peer's cgroup in the context of a connection's requests.
type peerKey struct{}

// The cgroup a connection's peer is in, as the kernel reports it.
type peerCgroup struct {
	path string // Cgroup v2 path of the process that opened the connection.
	err  error  // Why the cgroup could not be read; nil when path is set.
}

// The worker protocol's server for one worker.
type server struct {
	assigned control.Assignment // Worker the server answers.
	ctl      *control.Conn      // The agent's control connection.
	http     *http.Server       // Server of the worker protocol.
}

// Serves on listener the worker that the agent assigns over ctl, until the
// agent closes ctl or ctx ends. Every record logged once the worker is known
// names it. Once ctx ends, requests in progress get up to timeout to finish,
// and Serve returns nil. Closes listener and ctl before it returns.
func Serve(ctx context.Context, listener net.Listener, ctl *control.Conn, timeout time.Duration) error {
	defer ctl.Close()
	a, err := ctl.ReceiveAssignment()
	if err != nil {
		_ = listener.Close()
		return crex.From(err).
			Description(descServe).
			Err()
	}
	ctx = crex.WithLogAttrs(ctx, a.Identity.LogAttrs()...)
	s := newServer(a, ctl)
	slog.DebugContext(ctx, "serving the worker", "address", listener.Addr())
	served := make(chan error, 1)
	go func() {
		served <- crex.Catch(func() error {
			return s.http.Serve(listener)
		})
	}()
	closed := make(chan error, 1)
	go func() {
		closed <- crex.Catch(ctl.AwaitClose)
	}()
	select {
	case err := <-closed:
		_ = s.http.Close()
		<-served
		return crex.From(err).
			Description(descServe).
			Err()
	case err := <-served:
		return crex.From(crex.Explain(err)).
			Description(descServe).
			Reason("connections on %s could not be accepted", listener.Addr()).
			Err()
	case <-ctx.Done():
		return s.shutdown(ctx, served, timeout)
	}
}

// Shuts the server down once ctx ended, giving requests in progress up to
// timeout to finish, and waits for served, the server's end.
func (s *server) shutdown(ctx context.Context, served <-chan error, timeout time.Duration) error {
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), timeout)
	defer cancel()
	if err := s.http.Shutdown(shutdownCtx); err != nil {
		_ = s.http.Close()
		<-served
		return crex.From(crex.Explain(err)).
			Description(descServe).
			Reason("requests in progress did not finish within %v", crex.Safe(timeout)).
			Err()
	}
	<-served
	return nil
}

// Returns the server for the worker the assignment names.
//
// The server routes requests from the worker and forwards its readiness
// reports to the agent over the control connection (ctl). Every request's
// context names the worker in its log records. It does not come from the
// context of [Serve], so requests in progress are not cancelled when that
// context ends, and get the time a shutdown gives them.
func newServer(a control.Assignment, ctl *control.Conn) *server {
	s := &server{
		assigned: a,
		ctl:      ctl,
	}
	base := crex.WithLogAttrs(context.Background(), a.Identity.LogAttrs()...)
	s.http = &http.Server{
		Handler: s.handler(),
		BaseContext: func(net.Listener) context.Context {
			return base
		},
		ConnContext: withPeerCgroup,
	}
	return s
}

// Returns the server's handler: requests from the worker are routed, and
// every other request is refused.
func (s *server) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc(fmt.Sprintf("%s %s", http.MethodGet, worker.PatternIdentity), s.readIdentity)
	mux.HandleFunc(fmt.Sprintf("%s %s", http.MethodPut, worker.PatternReadiness), s.updateReadiness)
	mux.HandleFunc("/", endpointNotFound)
	routed := xhttp.Recover(mux, func(w http.ResponseWriter, r *http.Request, err error) {
		crex.LogError(r.Context(), crex.From(err).
			Description("cannot handle a worker's request").
			Blame(crex.BlameDeveloper).
			Err())
		writeError(w, worker.ErrorCodeInternalError, msgInternal)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.identified(r) {
			writeError(w, worker.ErrorCodeWorkerNotIdentified, msgNotIdentified)
			return
		}
		slog.DebugContext(r.Context(), "request received",
			"method", r.Method,
			"path", r.URL.Path,
		)
		routed.ServeHTTP(w, r)
	})
}

// Whether the process that opened r's connection is in a container of the
// worker, as the kernel reports its cgroup ([control.Assignment.Admits]).
//
// A refused request is logged at warning level, since only a process outside
// the worker can cause it.
func (s *server) identified(r *http.Request) bool {
	p, _ := r.Context().Value(peerKey{}).(peerCgroup)
	if p.err == nil && s.assigned.Admits(p.path) {
		return true
	}
	attrs := []any{"caller", p.path}
	if p.err != nil {
		attrs = append(attrs, "error", p.err)
	}
	slog.WarnContext(r.Context(), "request refused, since its caller is not in one of the worker's containers", attrs...)
	return false
}

// Answers with the worker's identity.
func (s *server) readIdentity(w http.ResponseWriter, _ *http.Request) {
	_ = xhttp.Write(w, worker.MediaTypeIdentity, worker.BodyFormat, http.StatusOK, s.assigned.Identity)
}

// Passes the readiness in request r on to the agent, with the cgroup of the
// process that sent it, and answers 204.
func (s *server) updateReadiness(w http.ResponseWriter, r *http.Request) {
	var rd worker.Readiness
	if err := xhttp.DecodeRequest(r, worker.MediaTypeReadiness, worker.BodyFormat, &rd); err != nil {
		writeError(w, worker.ErrorCodeInvalidRequest, msgInvalidReadiness)
		return
	}
	// The handler runs only for identified requests, whose peer cgroup is known.
	p, _ := r.Context().Value(peerKey{}).(peerCgroup)
	err := s.ctl.SendReport(control.Report{
		Cgroup:    p.path,
		Readiness: rd,
	})
	if err != nil {
		crex.LogError(r.Context(), crex.From(err).
			Description("cannot pass a worker's readiness on to the agent").
			Err())
		writeError(w, worker.ErrorCodeInternalError, msgInternal)
		return
	}
	slog.DebugContext(r.Context(), "readiness passed on to the agent",
		"cgroup", p.path,
		"readiness", rd.State,
	)
	w.WriteHeader(http.StatusNoContent)
}

// Answers a request that no route matches with [worker.ErrorCodeEndpointNotFound].
func endpointNotFound(w http.ResponseWriter, _ *http.Request) {
	writeError(w, worker.ErrorCodeEndpointNotFound, msgEndpointNotFound)
}

// Writes a [worker.Error] with code and message as the response.
func writeError(w http.ResponseWriter, code worker.ErrorCode, message string) {
	_ = xhttp.Write(w, worker.MediaTypeError, worker.BodyFormat, code.HTTPStatus(), worker.Error{
		Code:    code,
		Message: message,
	})
}

// Adds the cgroup of the process that opened c to ctx, for the requests on c.
//
// The kernel records the process when the connection is opened, so it is
// read once for each connection.
func withPeerCgroup(ctx context.Context, c net.Conn) context.Context {
	conn, ok := c.(*net.UnixConn)
	if !ok {
		return context.WithValue(ctx, peerKey{}, peerCgroup{
			err: crex.Newf(cgroup.ErrPeerNotFound, "the connection is not a Unix socket connection"),
		})
	}
	path, err := cgroup.Peer(conn)
	return context.WithValue(ctx, peerKey{}, peerCgroup{
		path: path,
		err:  err,
	})
}
