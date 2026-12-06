package workload

import (
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/cruciblehq/spec/workload"
	"github.com/cruciblehq/utils-go/codec"
)

func openTestSocket(t *testing.T, cgroup func() string) *Socket {
	t.Helper()
	sock, err := newServer(t).Open(testBlueprint, testReplica, testWorker, cgroup)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := sock.Close(); err != nil {
			t.Error(err)
		}
	})
	return sock
}

func get(t *testing.T, sock *Socket, path string) *http.Response {
	t.Helper()
	client := &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var dialer net.Dialer
			return dialer.DialContext(ctx, "unix", filepath.Join(sock.Dir(), workload.SocketName))
		},
	}}
	resp, err := client.Get("http://worker" + path)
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

// The cgroup of this process, which a socket must expect to answer it.
func ownCgroup(t *testing.T) string {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("only Linux reports the cgroup of a peer")
	}
	data, err := os.ReadFile("/proc/self/cgroup")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		if path, ok := strings.CutPrefix(line, "0::"); ok {
			return path
		}
	}
	t.Skip("this process is in no cgroup v2")
	return ""
}

func TestSocketAnswersWorker(t *testing.T) {
	cgroup := ownCgroup(t)
	sock := openTestSocket(t, func() string { return cgroup })
	resp := get(t, sock, workload.IdentityPath())
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}
	var got workload.Identity
	decodeBody(t, resp, &got)
	if got != testIdentity() {
		t.Errorf("identity = %+v, want %+v", got, testIdentity())
	}
}

func TestSocketUnknownEndpoint(t *testing.T) {
	cgroup := ownCgroup(t)
	sock := openTestSocket(t, func() string { return cgroup })
	checkError(t, get(t, sock, "/nothing"), workload.ErrorCodeEndpointNotFound)
}

func TestSocketRefusesWorkerWithoutContainer(t *testing.T) {
	sock := openTestSocket(t, func() string { return "" })
	checkError(t, get(t, sock, workload.IdentityPath()), workload.ErrorCodeWorkerNotIdentified)
}

func TestSocketRefusesOtherCgroup(t *testing.T) {
	sock := openTestSocket(t, func() string { return "/crux.acme.shop.1.0.0/slice/other" })
	checkError(t, get(t, sock, workload.IdentityPath()), workload.ErrorCodeWorkerNotIdentified)
}

func TestSocketMount(t *testing.T) {
	sock := openTestSocket(t, func() string { return "" })
	m := sock.Mount()
	if m.Destination != workload.SocketDir || m.Source != sock.Dir() {
		t.Errorf("Mount() = %+v, want %s mounted at %s", m, sock.Dir(), workload.SocketDir)
	}
}

func TestSocketCloseRemovesDir(t *testing.T) {
	sock, err := newServer(t).Open(testBlueprint, testReplica, testWorker, func() string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	if err := sock.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(sock.Dir()); !os.IsNotExist(err) {
		t.Errorf("Stat() = %v, want the directory removed", err)
	}
}
