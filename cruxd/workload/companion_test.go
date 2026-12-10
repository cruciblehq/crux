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
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/cruciblehq/crux/spec/workload"
	"github.com/cruciblehq/crux/utils/codec"
	"github.com/cruciblehq/crux/utils/crex"
)

const clientCommand = "client"

var testLogger = slog.New(slog.DiscardHandler)

func TestMain(m *testing.M) {
	// The agent starts companions from its own executable, which in tests is
	// the test binary, and the socket tests run clients from it.
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case CompanionCommand:
			os.Exit(runCompanion())
		case clientCommand:
			os.Exit(runClient(os.Args[2:]))
		}
	}
	os.Exit(m.Run())
}

func runCompanion() int {
	if err := RunCompanion(slog.New(slog.NewTextHandler(os.Stderr, nil))); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

func runClient(args []string) int {
	if len(args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: client <socket> <target>")
		return 2
	}
	resp, err := unixClient(args[0]).Get(fmt.Sprintf("http://worker%s", args[1]))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer resp.Body.Close()
	fmt.Println(resp.StatusCode)
	if _, err := io.Copy(os.Stdout, resp.Body); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

func unixClient(socket string) *http.Client {
	return &http.Client{
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				var dialer net.Dialer
				return dialer.DialContext(ctx, "unix", socket)
			},
		},
	}
}

func get(t *testing.T, socket, target string) *http.Response {
	t.Helper()
	resp, err := unixClient(socket).Get(fmt.Sprintf("http://worker%s", target))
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
	if err := codec.Decode(data, v, workload.BodyFormat); err != nil {
		t.Fatalf("decode: %v", err)
	}
}

func checkError(t *testing.T, resp *http.Response, code workload.ErrorCode) {
	t.Helper()
	if resp.StatusCode != code.HTTPStatus() {
		t.Errorf("status = %d, want %d", resp.StatusCode, code.HTTPStatus())
	}
	var e workload.Error
	decodeBody(t, resp, &e)
	if e.Code != code {
		t.Errorf("code = %q, want %q", e.Code, code)
	}
}

func companionEnds(t *testing.T) (string, net.Listener, *channel, *channel) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("companions run only on Linux")
	}
	// Socket paths are limited to about 100 bytes, which t.TempDir can exceed.
	dir, err := os.MkdirTemp("/tmp", "wl")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	socket := filepath.Join(dir, workload.SocketName)
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	ours, theirs, err := channelPair()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = listener.Close()
		_ = ours.Close()
		_ = theirs.Close()
	})
	return socket, listener, ours, theirs
}

func sendAssignment(t *testing.T, ch *channel, a assignment) {
	t.Helper()
	msg, err := codec.Encode(a, channelFormat)
	if err != nil {
		t.Fatal(err)
	}
	if err := ch.send(msg); err != nil {
		t.Fatal(err)
	}
}

func serveTestCompanion(t *testing.T, cgroup string) string {
	t.Helper()
	socket, listener, ours, theirs := companionEnds(t)
	sendAssignment(t, ours, assignment{
		Identity: testIdentity(),
		Cgroup:   cgroup,
	})
	done := make(chan error, 1)
	go func() {
		done <- serveCompanion(listener, theirs, testLogger)
	}()
	t.Cleanup(func() {
		_ = ours.Close()
		if err := <-done; err != nil {
			t.Errorf("serveCompanion() = %v, want nil once the channel closes", err)
		}
	})
	return socket
}

// The cgroup above the one of this process, so that the process counts as a
// container of the worker.
func parentCgroup(t *testing.T) string {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("only Linux reports the cgroup of a peer")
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

func TestCompanionAnswersWorker(t *testing.T) {
	socket := serveTestCompanion(t, parentCgroup(t))
	resp := get(t, socket, workload.IdentityPath())
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}
	var got workload.Identity
	decodeBody(t, resp, &got)
	if got != testIdentity() {
		t.Errorf("identity = %+v, want %+v", got, testIdentity())
	}
}

func TestCompanionUnknownEndpoint(t *testing.T) {
	socket := serveTestCompanion(t, parentCgroup(t))
	checkError(t, get(t, socket, "/nothing"), workload.ErrorCodeEndpointNotFound)
}

func TestCompanionRefusesOtherCgroup(t *testing.T) {
	socket := serveTestCompanion(t, "/crux.acme.shop.1.0.0/slice/other")
	checkError(t, get(t, socket, workload.IdentityPath()), workload.ErrorCodeWorkerNotIdentified)
}

func TestServeCompanion_InvalidAssignment(t *testing.T) {
	_, listener, ours, theirs := companionEnds(t)
	sendAssignment(t, ours, assignment{
		Identity: testIdentity(),
		Cgroup:   "crux/worker",
	})
	if err := serveCompanion(listener, theirs, testLogger); !errors.Is(err, ErrInvalidAssignment) {
		t.Errorf("serveCompanion() = %v, want %v", err, ErrInvalidAssignment)
	}
}

func TestServeCompanion_NoAssignment(t *testing.T) {
	_, listener, ours, theirs := companionEnds(t)
	if err := ours.Close(); err != nil {
		t.Fatal(err)
	}
	if err := serveCompanion(listener, theirs, testLogger); !errors.Is(err, io.EOF) {
		t.Errorf("serveCompanion() = %v, want %v", err, io.EOF)
	}
}

func TestServeCompanion_MessageAfterAssignment(t *testing.T) {
	_, listener, ours, theirs := companionEnds(t)
	sendAssignment(t, ours, assignment{
		Identity: testIdentity(),
		Cgroup:   "/crux/worker",
	})
	if err := ours.send([]byte("more")); err != nil {
		t.Fatal(err)
	}
	err := serveCompanion(listener, theirs, testLogger)
	if !errors.Is(err, ErrInvalidMessage) {
		t.Errorf("serveCompanion() = %v, want %v", err, ErrInvalidMessage)
	}
	if got := crex.BlameOf(err); got != crex.BlameDeveloper {
		t.Errorf("blame = %q, want %q", got, crex.BlameDeveloper)
	}
}
