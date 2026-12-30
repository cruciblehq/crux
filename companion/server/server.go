package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/cruciblehq/crux/companion"
	"github.com/cruciblehq/crux/companion/control"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/xhttp"
)

// Description of errors from [Serve].
const descServe = "failed to serve a worker's socket"

// Time a connection to the companion may wait for its next request before the
// companion closes it.
//
// An open connection holds a goroutine and a file descriptor in the companion,
// and a process that stops using one without closing it would hold them until
// it exits. RFC 7766 recommends that DNS servers close idle connections after
// a timeout of the order of seconds. The worker's socket uses the same, so
// every connection a worker opens to its companion behaves alike.
const idleTimeout = 10 * time.Second

// Messages of the errors the server answers with.
const (
	msgNotIdentified    = "the calling process is not the worker of this socket"
	msgEndpointNotFound = "the agent does not serve this request"
	msgInvalidReadiness = "the request body is not a readiness report"
	msgInternal         = "the agent failed while handling the request"
)

// The companion protocol's server for one worker.
type server struct {
	assigned control.Assignment // Worker the server answers.
	ctl      *control.Conn      // The agent's control connection.
	http     *http.Server       // Server of the companion protocol.
}

// Serves on listener the worker that the agent assigns over ctl, until the
// agent closes ctl or ctx ends. The worker's DNS queries are answered too, on
// the sockets the agent sends with the worker's names each time its container
// starts. Every record logged once the worker is known names it. Once ctx
// ends, requests in progress get up to timeout to finish, and Serve returns
// nil. Closes listener and ctl before it returns.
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
	names := &dnsServer{}
	defer names.close()
	closed := make(chan error, 1)
	go func() {
		closed <- crex.Catch(func() error {
			return answerNamesUntilClosed(ctx, ctl, names)
		})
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

// Answers the worker's DNS queries with each set of names the agent sends over
// ctl, on the sockets that come with it, until the agent closes ctl.
//
// Returns nil once ctl is closed. Records carry ctx's log attributes.
func answerNamesUntilClosed(ctx context.Context, ctl *control.Conn, names *dnsServer) error {
	for {
		n, packet, stream, err := ctl.ReceiveNames()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := names.serve(ctx, n, packet, stream); err != nil {
			return err
		}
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
// context ends, and get the time a shutdown gives them. A connection that
// sends no whole request within [idleTimeout] is closed.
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
		ReadTimeout: idleTimeout,
		IdleTimeout: idleTimeout,
	}
	return s
}

// Returns the server's handler: requests from the worker are routed, and
// every other request is refused.
func (s *server) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc(fmt.Sprintf("%s %s", http.MethodGet, companion.PatternIdentity), s.readIdentity)
	mux.HandleFunc(fmt.Sprintf("%s %s", http.MethodPut, companion.PatternReadiness), s.updateReadiness)
	mux.HandleFunc("/", endpointNotFound)
	routed := xhttp.Recover(mux, func(w http.ResponseWriter, r *http.Request, err error) {
		crex.LogError(r.Context(), crex.From(err).
			Description("failed to handle a worker's request").
			Blame(crex.BlameDeveloper).
			Err())
		writeError(w, companion.ErrorCodeInternalError, msgInternal)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.identified(r) {
			writeError(w, companion.ErrorCodeWorkerNotIdentified, msgNotIdentified)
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
	p := peerCgroupOf(r.Context())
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
	_ = xhttp.Write(w, companion.MediaTypeIdentity, companion.BodyFormat, http.StatusOK, s.assigned.Identity)
}

// Passes the readiness in request r on to the agent, with the cgroup of the
// process that sent it, and answers 204.
func (s *server) updateReadiness(w http.ResponseWriter, r *http.Request) {
	var rd companion.WorkerReadiness
	if err := xhttp.DecodeRequest(r, companion.MediaTypeReadiness, companion.BodyFormat, &rd); err != nil {
		writeError(w, companion.ErrorCodeInvalidRequest, msgInvalidReadiness)
		return
	}
	// The handler runs only for identified requests, whose peer cgroup is known.
	p := peerCgroupOf(r.Context())
	err := s.ctl.SendReport(control.Report{
		Cgroup:    p.path,
		Readiness: rd,
	})
	if err != nil {
		crex.LogError(r.Context(), crex.From(err).
			Description("failed to pass a worker's readiness on to the agent").
			Err())
		writeError(w, companion.ErrorCodeInternalError, msgInternal)
		return
	}
	slog.DebugContext(r.Context(), "readiness passed on to the agent",
		"cgroup", p.path,
		"readiness", rd.State,
	)
	w.WriteHeader(http.StatusNoContent)
}

// Answers a request that no route matches with [companion.ErrorCodeEndpointNotFound].
func endpointNotFound(w http.ResponseWriter, _ *http.Request) {
	writeError(w, companion.ErrorCodeEndpointNotFound, msgEndpointNotFound)
}

// Writes a [companion.Error] with code and message as the response.
func writeError(w http.ResponseWriter, code companion.ErrorCode, message string) {
	_ = xhttp.Write(w, companion.MediaTypeError, companion.BodyFormat, code.HTTPStatus(), companion.Error{
		Code:    code,
		Message: message,
	})
}
