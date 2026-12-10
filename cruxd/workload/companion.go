package workload

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"

	"github.com/cruciblehq/crux/cruxd/cgroup"
	"github.com/cruciblehq/crux/spec/workload"
	"github.com/cruciblehq/crux/utils/codec"
	"github.com/cruciblehq/crux/utils/crex"
	"github.com/cruciblehq/crux/utils/httpx"
	"github.com/cruciblehq/crux/utils/peer"
)

// Command line argument that starts cruxd as the companion of a worker.
const CompanionCommand = "companion"

// File descriptors through which the agent hands a companion what it serves.
const (
	listenerFD = 3 // Listening socket of the worker.
	channelFD  = 4 // The companion's end of its channel to the agent.
)

// Description of errors from companions.
const descServe = "cannot serve the socket of a worker"

// Messages of the errors a companion answers with.
const (
	msgNotIdentified    = "the calling process is not the worker of this socket"
	msgEndpointNotFound = "the agent does not serve this request"
	msgInternal         = "the agent failed while handling the request"
)

// Key of the cgroup of the peer of a connection in the context of its requests.
type peerKey struct{}

// The cgroup of the peer of a connection, as the kernel reports it.
type peerCgroup struct {
	path string // Cgroup v2 path of the process that opened the connection.
	err  error  // Why the cgroup could not be read; nil when path is set.
}

// The server of the workload protocol for one worker, in its companion.
type companion struct {
	assignment assignment   // Worker the companion serves.
	logger     *slog.Logger // Logger whose records name the worker.
	server     *http.Server // Server of the workload protocol.
}

// Serves the socket of one worker as its companion, until the agent closes the
// channel to it.
//
// The agent starts the companion with the listening socket of the worker as
// [listenerFD] and its end of the channel as [channelFD], and sends the
// worker over the channel ([Server.Open]). Records go to logger, and each
// names the worker.
func RunCompanion(logger *slog.Logger) error {
	ch, err := inheritedChannel()
	if err != nil {
		return err
	}
	listener, err := inheritedListener()
	if err != nil {
		_ = ch.Close()
		return err
	}
	return serveCompanion(listener, ch, logger)
}

// Returns the companion's end of the channel to the agent, from [channelFD].
func inheritedChannel() (*channel, error) {
	f := os.NewFile(channelFD, "channel")
	defer f.Close()
	ch, err := inheritChannel(f)
	if err != nil {
		return nil, inheritError(err)
	}
	return ch, nil
}

// Returns the listening socket of the worker, from [listenerFD].
func inheritedListener() (net.Listener, error) {
	f := os.NewFile(listenerFD, "listener")
	defer f.Close()
	listener, err := net.FileListener(f)
	if err != nil {
		return nil, inheritError(crex.Explain(err))
	}
	return listener, nil
}

// Wraps err, a failure to take up what the agent hands a companion.
func inheritError(err error) error {
	return crex.From(err).
		Description(descServe).
		Recovery("Leave 'cruxd %s' to the agent, which starts it for each worker.", crex.Safe(CompanionCommand)).
		Err()
}

// Serves on listener the worker that the agent sends over ch, until the agent
// closes ch.
//
// Closes listener and ch before it returns.
func serveCompanion(listener net.Listener, ch *channel, logger *slog.Logger) error {
	defer ch.Close()
	a, err := receiveAssignment(ch)
	if err != nil {
		_ = listener.Close()
		return err
	}
	c := newCompanion(a, logger)
	served := make(chan error, 1)
	go func() {
		served <- c.server.Serve(listener)
	}()
	closed := make(chan error, 1)
	go func() {
		closed <- awaitClose(ch)
	}()
	select {
	case err := <-closed:
		_ = c.server.Close()
		<-served
		return err
	case err := <-served:
		return crex.From(crex.Explain(err)).
			Description(descServe).
			Err()
	}
}

// Receives the worker that the agent sends first over ch, and checks it.
func receiveAssignment(ch *channel) (assignment, error) {
	msg, err := ch.receive()
	if err != nil {
		return assignment{}, crex.From(err).
			Description(descServe).
			Reason("no assignment arrived from the agent").
			Err()
	}
	var a assignment
	if err := codec.Decode(msg, &a, channelFormat); err != nil {
		return assignment{}, crex.From(err).
			Is(ErrInvalidAssignment).
			Description(descServe).
			Err()
	}
	if err := a.Validate(); err != nil {
		return assignment{}, crex.From(err).
			Description(descServe).
			Err()
	}
	return a, nil
}

// Waits for the agent to close ch.
//
// The agent sends nothing after the assignment, so a message fails with
// [ErrInvalidMessage].
func awaitClose(ch *channel) error {
	_, err := ch.receive()
	if errors.Is(err, io.EOF) {
		return nil
	}
	if err != nil {
		return crex.From(err).
			Description(descServe).
			Err()
	}
	return crex.Fail(ErrInvalidMessage).
		Description(descServe).
		Reason("the agent sent a message after the assignment").
		Blame(crex.BlameDeveloper).
		Err()
}

// Returns the companion that serves the worker of a, with records going to
// logger.
func newCompanion(a assignment, logger *slog.Logger) *companion {
	c := &companion{
		assignment: a,
		logger:     logger.With(identityAttrs(a.Identity)...),
	}
	c.server = &http.Server{
		Handler:     c.handler(),
		ConnContext: withPeer,
	}
	return c
}

// Returns the handler of the companion: requests from the worker are routed,
// and every other request is refused.
func (c *companion) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc(fmt.Sprintf("%s %s", http.MethodGet, workload.PatternIdentity), c.readIdentity)
	mux.HandleFunc("/", endpointNotFound)
	routed := httpx.Recover(mux, func(w http.ResponseWriter, _ *http.Request, err error) {
		crex.LogError(c.logger, crex.From(err).
			Description("cannot handle a request of a worker").
			Blame(crex.BlameDeveloper).
			Err())
		writeError(w, workload.ErrorCodeInternalError, msgInternal)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !c.identified(r) {
			writeError(w, workload.ErrorCodeWorkerNotIdentified, msgNotIdentified)
			return
		}
		routed.ServeHTTP(w, r)
	})
}

// Whether the process that opened the connection of r belongs to the worker,
// as the kernel reports its cgroup ([cgroup.InContainer]).
//
// A refused request is logged at warning level, since only a process outside
// the worker can cause it.
func (c *companion) identified(r *http.Request) bool {
	p, _ := r.Context().Value(peerKey{}).(peerCgroup)
	if p.err == nil && cgroup.InContainer(c.assignment.Cgroup, p.path) {
		return true
	}
	attrs := []any{"caller", p.path}
	if p.err != nil {
		attrs = append(attrs, "error", p.err)
	}
	c.logger.Warn("request refused: the caller is not the worker of the socket", attrs...)
	return false
}

// Answers with the identity of the worker.
func (c *companion) readIdentity(w http.ResponseWriter, _ *http.Request) {
	_ = httpx.Write(w, workload.MediaTypeIdentity, workload.BodyFormat, http.StatusOK, c.assignment.Identity)
}

// Answers a request that no route matches with
// [workload.ErrorCodeEndpointNotFound].
func endpointNotFound(w http.ResponseWriter, _ *http.Request) {
	writeError(w, workload.ErrorCodeEndpointNotFound, msgEndpointNotFound)
}

// Writes a [workload.Error] with code and message as the response.
func writeError(w http.ResponseWriter, code workload.ErrorCode, message string) {
	_ = httpx.Write(w, workload.MediaTypeError, workload.BodyFormat, code.HTTPStatus(), workload.Error{
		Code:    code,
		Message: message,
	})
}

// Adds the cgroup of the process that opened c to ctx, for the requests on c.
//
// The kernel records the process when the connection is opened, so it is
// read once for each connection.
func withPeer(ctx context.Context, c net.Conn) context.Context {
	conn, ok := c.(*net.UnixConn)
	if !ok {
		return context.WithValue(ctx, peerKey{}, peerCgroup{
			err: crex.Newf(peer.ErrPeerNotFound, "the connection is not a Unix socket connection"),
		})
	}
	path, err := peer.Cgroup(conn)
	return context.WithValue(ctx, peerKey{}, peerCgroup{
		path: path,
		err:  err,
	})
}
