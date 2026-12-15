package supervisor

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/cruciblehq/crux/cgroup"
	"github.com/cruciblehq/crux/codec"
	"github.com/cruciblehq/crux/worker"
	"github.com/cruciblehq/crux/worker/control"
)

const (
	clientCommand = "client"
	serverPackage = "github.com/cruciblehq/crux/cmd/cruxw"
)

// Where there is no go command, such as on an instance, the cruxw program is
// built beforehand and passed with -cruxw.
var serverFlag = flag.String("cruxw", "", "path of the cruxw program; built with the go command when empty")

var (
	buildOnce sync.Once
	buildDir  string
	buildOut  []byte
	buildErr  error
)

func TestMain(m *testing.M) {
	// The socket tests run clients from the test binary, in the cgroups they
	// call from.
	if len(os.Args) > 1 && os.Args[1] == clientCommand {
		os.Exit(runClient(os.Args[2:]))
	}
	flag.Parse()
	code := m.Run()
	if buildDir != "" {
		_ = os.RemoveAll(buildDir)
	}
	os.Exit(code)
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

func serverProgram(t *testing.T) string {
	t.Helper()
	if *serverFlag != "" {
		return *serverFlag
	}
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Skip("building cruxw takes the go command; pass -cruxw with the path of a cruxw program")
	}
	buildOnce.Do(func() {
		buildDir, buildErr = os.MkdirTemp("", "cruxw")
		if buildErr == nil {
			buildOut, buildErr = exec.Command(goTool, "build", "-o", buildDir, serverPackage).CombinedOutput()
		}
	})
	if buildErr != nil {
		t.Fatalf("go build %s: %v\n%s", serverPackage, buildErr, buildOut)
	}
	return filepath.Join(buildDir, "cruxw")
}

func workerCgroup(t *testing.T) string {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("servers of workers run only on Linux")
	}
	if os.Geteuid() != 0 {
		t.Skip("a server runs in a cgroup of its own, and creating one takes root")
	}
	if _, err := os.Stat(filepath.Join(cgroup.Root, "cgroup.controllers")); err != nil {
		t.Skip("no cgroup v2 hierarchy is mounted")
	}
	base := fmt.Sprintf("/socket-test-%s", rand.Text())
	t.Cleanup(func() {
		if err := cgroup.Remove(base); err != nil {
			t.Error(err)
		}
	})
	return path.Join(base, "worker")
}

func openTestSocket(t *testing.T, cgroupPath string) *Socket {
	t.Helper()
	sock, err := newOpener(t, serverProgram(t)).Open(testBlueprint, testReplica, testWorker, cgroupPath)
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

func socketPath(sock *Socket) string {
	return filepath.Join(sock.dir, worker.SocketName)
}

func checkError(t *testing.T, resp *http.Response, code worker.ErrorCode) {
	t.Helper()
	if resp.StatusCode != code.HTTPStatus() {
		t.Errorf("status = %d, want %d", resp.StatusCode, code.HTTPStatus())
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	var e worker.Error
	if err := codec.Decode(data, &e, worker.BodyFormat); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if e.Code != code {
		t.Errorf("code = %q, want %q", e.Code, code)
	}
}

func callFrom(t *testing.T, sock *Socket, cgroupPath, target string) (int, []byte) {
	t.Helper()
	if err := cgroup.Create(cgroupPath); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	cmd := exec.Command("/proc/self/exe", clientCommand, socketPath(sock), target)
	cmd.Stdout = &out
	cmd.Stderr = os.Stderr
	if err := cgroup.Start(cmd, cgroupPath); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	status, body, _ := strings.Cut(out.String(), "\n")
	code, err := strconv.Atoi(status)
	if err != nil {
		t.Fatal(err)
	}
	return code, []byte(body)
}

func TestSocketAnswersWorker(t *testing.T) {
	cg := workerCgroup(t)
	sock := openTestSocket(t, cg)
	code, body := callFrom(t, sock, path.Join(cg, "container"), worker.IdentityPath())
	if code != http.StatusOK {
		t.Fatalf("status = %d, want %d", code, http.StatusOK)
	}
	var got worker.Identity
	if err := codec.Decode(body, &got, worker.BodyFormat); err != nil {
		t.Fatal(err)
	}
	if got != testIdentity() {
		t.Errorf("identity = %+v, want %+v", got, testIdentity())
	}
}

func TestSocketRefusesOtherProcess(t *testing.T) {
	sock := openTestSocket(t, workerCgroup(t))
	resp, err := unixClient(socketPath(sock)).Get(fmt.Sprintf("http://worker%s", worker.IdentityPath()))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	checkError(t, resp, worker.ErrorCodeWorkerNotIdentified)
}

func TestSocketRefusesServerCgroup(t *testing.T) {
	sock := openTestSocket(t, workerCgroup(t))
	if code, _ := callFrom(t, sock, sock.serverCgroup, worker.IdentityPath()); code != http.StatusForbidden {
		t.Errorf("status = %d, want %d", code, http.StatusForbidden)
	}
}

func TestSocketServerCgroup(t *testing.T) {
	cg := workerCgroup(t)
	sock := openTestSocket(t, cg)
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/cgroup", sock.process.cmd.Process.Pid))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.TrimSpace(string(data)), fmt.Sprintf("0::%s", control.ServerCgroup(cg)); got != want {
		t.Errorf("cgroup = %q, want %q", got, want)
	}
}

func TestSocketMount(t *testing.T) {
	sock := openTestSocket(t, workerCgroup(t))
	m := sock.Mount()
	if m.Destination != worker.SocketDir || m.Source != sock.dir {
		t.Errorf("Mount() = %+v, want %s mounted at %s", m, sock.dir, worker.SocketDir)
	}
}

func TestSocketCloseRemovesDirAndCgroup(t *testing.T) {
	cg := workerCgroup(t)
	sock, err := newOpener(t, serverProgram(t)).Open(testBlueprint, testReplica, testWorker, cg)
	if err != nil {
		t.Fatal(err)
	}
	if err := sock.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(sock.dir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Stat(dir) = %v, want %v", err, os.ErrNotExist)
	}
	if _, err := os.Stat(filepath.Join(cgroup.Root, sock.serverCgroup)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Stat(cgroup) = %v, want %v", err, os.ErrNotExist)
	}
}

func TestSocketRestartsServer(t *testing.T) {
	cg := workerCgroup(t)
	sock := openTestSocket(t, cg)
	data, err := os.ReadFile(filepath.Join(cgroup.Root, sock.serverCgroup, "cgroup.procs"))
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		t.Fatal(err)
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		t.Fatal(err)
	}
	if err := proc.Kill(); err != nil {
		t.Fatal(err)
	}
	// The connection waits in the kernel until the server started again accepts it.
	if code, _ := callFrom(t, sock, path.Join(cg, "container"), worker.IdentityPath()); code != http.StatusOK {
		t.Errorf("status = %d, want %d", code, http.StatusOK)
	}
}

func TestSocketMissingProgram(t *testing.T) {
	cg := workerCgroup(t)
	_, err := newOpener(t, "/nonexistent/cruxw").Open(testBlueprint, testReplica, testWorker, cg)
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Open() = %v, want %v", err, os.ErrNotExist)
	}
	if _, err := os.Stat(filepath.Join(cgroup.Root, control.ServerCgroup(cg))); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Stat(cgroup) = %v, want %v", err, os.ErrNotExist)
	}
}
