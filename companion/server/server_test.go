package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/cruciblehq/crux/codec"
	"github.com/cruciblehq/crux/companion"
	"github.com/cruciblehq/crux/companion/control"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest/bundle"
)

const testTimeout = time.Second

func testIdentity() companion.WorkerIdentity {
	return companion.WorkerIdentity{
		Blueprint: bundle.BlueprintID{Name: "acme/shop", Version: "1.0.0"},
		Service:   "api",
		Replica:   "api-1",
		Worker:    "main",
	}
}

func get(t *testing.T, socket, target string) *http.Response {
	t.Helper()
	client := &http.Client{
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				var dialer net.Dialer
				return dialer.DialContext(ctx, "unix", socket)
			},
		},
	}
	resp, err := client.Get(fmt.Sprintf("http://worker%s", target))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func decodeBody(t *testing.T, resp *http.Response, v any) {
	t.Helper()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if err := codec.Decode(data, v, companion.BodyFormat); err != nil {
		t.Fatalf("decode: %v", err)
	}
}

func checkError(t *testing.T, resp *http.Response, code companion.ErrorCode) {
	t.Helper()
	if resp.StatusCode != code.HTTPStatus() {
		t.Errorf("status = %d, want %d", resp.StatusCode, code.HTTPStatus())
	}
	var e companion.Error
	decodeBody(t, resp, &e)
	if e.Code != code {
		t.Errorf("code = %q, want %q", e.Code, code)
	}
}

func companionEnds(t *testing.T) (string, net.Listener, *control.Conn, *control.Conn) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("companions run only on Linux")
	}
	// Socket paths are limited to about 100 bytes, which t.TempDir can exceed.
	dir, err := os.MkdirTemp("/tmp", "sc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	socket := filepath.Join(dir, companion.SocketName)
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	agent, own, err := control.Pair()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = listener.Close()
		_ = agent.Close()
		_ = own.Close()
	})
	return socket, listener, agent, own
}

func assign(t *testing.T, ctl *control.Conn, cgroup string) {
	t.Helper()
	err := ctl.SendAssignment(control.Assignment{
		Identity: testIdentity(),
		Cgroup:   cgroup,
	})
	if err != nil {
		t.Fatal(err)
	}
}

func serveTest(t *testing.T, cgroup string) string {
	t.Helper()
	socket, _ := serveWithAgent(t, cgroup)
	return socket
}

func serveWithAgent(t *testing.T, cgroup string) (string, *control.Conn) {
	t.Helper()
	socket, listener, agent, own := companionEnds(t)
	assign(t, agent, cgroup)
	done := make(chan error, 1)
	go func() {
		done <- Serve(context.Background(), listener, own, testTimeout)
	}()
	t.Cleanup(func() {
		_ = agent.Close()
		if err := <-done; err != nil {
			t.Errorf("Serve() = %v, want nil once the control connection closes", err)
		}
	})
	return socket, agent
}

func put(t *testing.T, socket, target, contentType, body string) *http.Response {
	t.Helper()
	client := &http.Client{
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				var dialer net.Dialer
				return dialer.DialContext(ctx, "unix", socket)
			},
		},
	}
	req, err := http.NewRequest(http.MethodPut, fmt.Sprintf("http://worker%s", target), strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", contentType)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

// The cgroup above the one of this process, so that the process counts as a
// container of the worker.
func parentCgroup(t *testing.T) string {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("only Linux reports a peer's cgroup")
	}
	data, err := os.ReadFile("/proc/self/cgroup")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		if own, ok := strings.CutPrefix(line, "0::"); ok && path.Dir(own) != "/" {
			return path.Dir(own)
		}
	}
	t.Skip("this process is in no cgroup v2 below another cgroup")
	return ""
}

func TestServeAnswersWorker(t *testing.T) {
	socket := serveTest(t, parentCgroup(t))
	resp := get(t, socket, companion.IdentityPath())
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}
	var got companion.WorkerIdentity
	decodeBody(t, resp, &got)
	if got != testIdentity() {
		t.Errorf("identity = %+v, want %+v", got, testIdentity())
	}
}

func TestServeUnknownEndpoint(t *testing.T) {
	socket := serveTest(t, parentCgroup(t))
	checkError(t, get(t, socket, "/nothing"), companion.ErrorCodeEndpointNotFound)
}

func TestNewServerClosesIdleConnections(t *testing.T) {
	s := newServer(control.Assignment{Identity: testIdentity()}, nil)
	if s.http.ReadTimeout != idleTimeout || s.http.IdleTimeout != idleTimeout {
		t.Errorf("ReadTimeout, IdleTimeout = %v, %v, want %v", s.http.ReadTimeout, s.http.IdleTimeout, idleTimeout)
	}
}

func TestServeUpdateReadiness(t *testing.T) {
	socket, agent := serveWithAgent(t, parentCgroup(t))
	resp := put(t, socket, companion.ReadinessPath(), companion.MediaTypeReadiness.With(companion.BodyFormat), `{"state":"ready"}`)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusNoContent)
	}
	r, err := agent.ReceiveReport()
	if err != nil {
		t.Fatal(err)
	}
	if r.Readiness.State != companion.WorkerReadinessReady {
		t.Errorf("report = %+v, want ready", r)
	}
	if !strings.HasPrefix(r.Cgroup, parentCgroup(t)) {
		t.Errorf("report cgroup = %q, want one below %q", r.Cgroup, parentCgroup(t))
	}
}

func TestServeUpdateReadiness_WrongType(t *testing.T) {
	socket := serveTest(t, parentCgroup(t))
	resp := put(t, socket, companion.ReadinessPath(), companion.MediaTypeIdentity.With(companion.BodyFormat), `{"state":"ready"}`)
	checkError(t, resp, companion.ErrorCodeInvalidRequest)
}

func TestServeUpdateReadiness_UnknownState(t *testing.T) {
	socket := serveTest(t, parentCgroup(t))
	resp := put(t, socket, companion.ReadinessPath(), companion.MediaTypeReadiness.With(companion.BodyFormat), `{"state":"busy"}`)
	checkError(t, resp, companion.ErrorCodeInvalidRequest)
}

func TestServeUpdateReadiness_NoState(t *testing.T) {
	socket := serveTest(t, parentCgroup(t))
	resp := put(t, socket, companion.ReadinessPath(), companion.MediaTypeReadiness.With(companion.BodyFormat), `{}`)
	checkError(t, resp, companion.ErrorCodeInvalidRequest)
}

func TestServeUpdateReadiness_NotJSON(t *testing.T) {
	socket := serveTest(t, parentCgroup(t))
	resp := put(t, socket, companion.ReadinessPath(), companion.MediaTypeReadiness.With(companion.BodyFormat), "ready")
	checkError(t, resp, companion.ErrorCodeInvalidRequest)
}

func TestServeRefusesOtherCgroup(t *testing.T) {
	socket := serveTest(t, "/crux.acme.shop.1.0.0/slice/other")
	checkError(t, get(t, socket, companion.IdentityPath()), companion.ErrorCodeWorkerNotIdentified)
}

func TestServe_InvalidAssignment(t *testing.T) {
	_, listener, agent, own := companionEnds(t)
	// SendAssignment refuses an invalid assignment, so it is written to the socket directly.
	msg, err := codec.Encode(control.Assignment{
		Identity: testIdentity(),
		Cgroup:   "crux/worker",
	}, codec.JSON)
	if err != nil {
		t.Fatal(err)
	}
	f, err := agent.File()
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.Write(msg); err != nil {
		t.Fatal(err)
	}
	if err := Serve(context.Background(), listener, own, testTimeout); !errors.Is(err, control.ErrInvalidAssignment) {
		t.Errorf("Serve() = %v, want %v", err, control.ErrInvalidAssignment)
	}
}

func TestServe_NoAssignment(t *testing.T) {
	_, listener, agent, own := companionEnds(t)
	if err := agent.Close(); err != nil {
		t.Fatal(err)
	}
	if err := Serve(context.Background(), listener, own, testTimeout); !errors.Is(err, io.EOF) {
		t.Errorf("Serve() = %v, want %v", err, io.EOF)
	}
}

func TestServe_MessageAfterAssignment(t *testing.T) {
	_, listener, agent, own := companionEnds(t)
	assign(t, agent, "/crux/worker")
	assign(t, agent, "/crux/worker")
	err := Serve(context.Background(), listener, own, testTimeout)
	if !errors.Is(err, control.ErrInvalidMessage) {
		t.Errorf("Serve() = %v, want %v", err, control.ErrInvalidMessage)
	}
	if got := crex.BlameOf(err); got != crex.BlameDeveloper {
		t.Errorf("blame = %q, want %q", got, crex.BlameDeveloper)
	}
}

func TestServe_StopsWhenContextEnds(t *testing.T) {
	_, listener, agent, own := companionEnds(t)
	assign(t, agent, "/crux/worker")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- Serve(ctx, listener, own, testTimeout)
	}()
	cancel()
	if err := <-done; err != nil {
		t.Errorf("Serve() = %v, want nil once the context ends", err)
	}
}

func TestServeAnswersNames(t *testing.T) {
	_, agent := serveWithAgent(t, "/crux/worker")
	packet, stream, udpAddr, _ := nameSockets(t)
	defer packet.Close()
	defer stream.Close()
	names := control.Names{
		Addresses: map[string]netip.Addr{
			"sql.db.internal.": testAddr,
		},
	}
	if err := agent.SendNames(names, packet, stream); err != nil {
		t.Fatal(err)
	}
	conn, err := net.Dial("udp", udpAddr.String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	// The socket is bound already, so the query waits in it until the server reads.
	if _, err := conn.Write(aaaaQuery(t)); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, maxMessageSize)
	n, err := conn.Read(buf)
	if err != nil {
		t.Fatal(err)
	}
	checkAddress(t, parseResponse(t, buf[:n]))
}
