package workload

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/opencontainers/runtime-spec/specs-go"

	"github.com/cruciblehq/spec/workload"
	"github.com/cruciblehq/utils-go/crex"
	"github.com/cruciblehq/utils-go/file"
	"github.com/cruciblehq/utils-go/httpx"
	"github.com/cruciblehq/utils-go/peer"
)

// Descriptions of errors from sockets.
const (
	descOpenSocket  = "cannot open the socket of a worker"
	descCloseSocket = "cannot close the socket of a worker"
)

// Limits on what one request of a worker may hold.
const (
	maxHeaderBytes    = 8 << 10          // Size of the headers of a request.
	maxBodyBytes      = 1 << 20          // Size of the body of a request.
	readHeaderTimeout = 5 * time.Second  // Time to send the headers of a request.
	idleTimeout       = 60 * time.Second // Time a connection may stay idle.
)

// Permission mode of the socket of a worker. Any user of the worker may open
// it, since the socket identifies the container, not the user.
const socketMode os.FileMode = 0o666

// Options of the mount of a socket directory in a worker container. The
// worker reads the socket and can change nothing else in the directory.
var mountOptions = []string{"rbind", "ro", "nosuid", "nodev", "noexec"}

// Messages of the errors a socket answers with.
const (
	msgNotIdentified    = "the calling process is not the worker of this socket"
	msgEndpointNotFound = "the agent does not serve this request"
	msgInternal         = "the agent failed while handling the request"
)

// The socket through which one worker talks to its agent.
//
// The socket lives in a directory of its own, which is mounted into the
// worker's containers ([Socket.Mount]). It answers only processes in the
// cgroup that cgroup returns, which follows the worker from container to
// container as it restarts.
type Socket struct {
	dir      string            // Directory on the instance that holds the socket.
	identity workload.Identity // Worker the socket belongs to.
	cgroup   func() string     // Cgroup of the worker's current container, or "" when it has none.
	server   *http.Server      // Server of the workload protocol on the socket.
}

// Key of the cgroup of the peer of a connection in the context of its requests.
type peerKey struct{}

// The cgroup of the peer of a connection, as the kernel reports it.
type peerCgroup struct {
	path string // Cgroup v2 path of the process that opened the connection.
	err  error  // Why the cgroup could not be read; nil when path is set.
}

// Opens a socket for the worker identity in dir, a directory that must not
// exist, and serves it until [Socket.Close].
func openSocket(dir string, identity workload.Identity, cgroup func() string) (*Socket, error) {
	if err := identity.Validate(); err != nil {
		return nil, err
	}
	listener, err := listen(dir)
	if err != nil {
		return nil, err
	}
	s := &Socket{
		dir:      dir,
		identity: identity,
		cgroup:   cgroup,
	}
	s.server = &http.Server{
		Handler:           s.handler(),
		ReadHeaderTimeout: readHeaderTimeout,
		IdleTimeout:       idleTimeout,
		MaxHeaderBytes:    maxHeaderBytes,
		ConnContext:       withPeer,
	}
	go s.serve(listener)
	return s, nil
}

// Creates dir, a directory that must not exist, and listens on a socket in it
// that every user may open.
//
// The directory is readable by every user but written only by its owner, so no
// worker can create or replace a socket in it. It is removed when the socket
// cannot be created.
func listen(dir string) (*net.UnixListener, error) {
	if err := os.Mkdir(dir, file.DefaultDirMode); err != nil {
		return nil, crex.From(crex.Explain(err)).
			Description(descOpenSocket).
			Reason("the directory %s could not be created", dir).
			Err()
	}
	path := filepath.Join(dir, workload.SocketName)
	listener, err := net.ListenUnix("unix", &net.UnixAddr{
		Name: path,
		Net:  "unix",
	})
	if err == nil {
		if err = os.Chmod(path, socketMode); err != nil {
			_ = listener.Close()
		}
	}
	if err != nil {
		_ = os.RemoveAll(dir)
		return nil, crex.From(crex.Explain(err)).
			Description(descOpenSocket).
			Reason("the socket %s could not be created", path).
			Err()
	}
	return listener, nil
}

// Returns the directory on the instance that holds the socket.
func (s *Socket) Dir() string {
	return s.dir
}

// Returns the mount that places the socket at [workload.SocketPath] in a
// container of the worker.
func (s *Socket) Mount() specs.Mount {
	return specs.Mount{
		Destination: workload.SocketDir,
		Type:        "bind",
		Source:      s.dir,
		Options:     mountOptions,
	}
}

// Stops serving, closing every connection, and removes the directory of the
// socket.
func (s *Socket) Close() error {
	closeErr := s.server.Close()
	if err := os.RemoveAll(s.dir); err != nil {
		return crex.From(crex.Explain(err)).
			Description(descCloseSocket).
			Reason("the directory %s could not be removed", s.dir).
			Err()
	}
	if closeErr != nil {
		return crex.From(closeErr).
			Description(descCloseSocket).
			Err()
	}
	return nil
}

// Serves the workload protocol on listener until the socket is closed.
//
// A failure of the listener ends the socket, and is logged, since nothing
// waits for it.
func (s *Socket) serve(listener net.Listener) {
	if err := s.server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		crex.LogError(slog.Default(), crex.From(err).
			Description("the socket of a worker stopped serving").
			Err(),
			"socket", s.dir,
		)
	}
}

// Returns the handler of the socket: requests from the worker are routed, and
// every other request is refused.
func (s *Socket) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc(fmt.Sprintf("%s %s", http.MethodGet, workload.PatternIdentity), s.readIdentity)
	mux.HandleFunc("/", endpointNotFound)
	routed := httpx.Recover(mux, func(w http.ResponseWriter, _ *http.Request, err error) {
		crex.LogError(slog.Default(), crex.From(err).
			Description("cannot handle a request of a worker").
			Blame(crex.BlameDeveloper).
			Err(),
			"socket", s.dir,
		)
		writeError(w, workload.ErrorCodeInternalError, msgInternal)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.identified(r) {
			writeError(w, workload.ErrorCodeWorkerNotIdentified, msgNotIdentified)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
		routed.ServeHTTP(w, r)
	})
}

// Whether the process that opened the connection of r is in the cgroup of the
// worker's current container, or in a cgroup below it.
//
// A refused request is logged at warning level, since only a process outside
// the worker can cause it.
func (s *Socket) identified(r *http.Request) bool {
	expected := s.cgroup()
	p, _ := r.Context().Value(peerKey{}).(peerCgroup)
	if p.err == nil && expected != "" && (p.path == expected || strings.HasPrefix(p.path, expected+"/")) {
		return true
	}
	attrs := []any{"socket", s.dir, "worker", s.identity.Worker, "caller", p.path}
	if p.err != nil {
		attrs = append(attrs, "error", p.err)
	}
	slog.Warn("request refused: the caller is not the worker of the socket", attrs...)
	return false
}

// Answers with the identity of the worker of the socket.
func (s *Socket) readIdentity(w http.ResponseWriter, _ *http.Request) {
	_ = httpx.Write(w, workload.MediaTypeIdentity, workload.BodyFormat, http.StatusOK, s.identity)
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
