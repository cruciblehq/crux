package workload

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/cruciblehq/crux/cruxd/cgroup"
	"github.com/cruciblehq/crux/spec/workload"
	"github.com/cruciblehq/crux/utils/codec"
)

func workerCgroup(t *testing.T) string {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("companions run only on Linux")
	}
	if os.Geteuid() != 0 {
		t.Skip("a companion runs in a cgroup of its own, and creating one takes root")
	}
	if _, err := os.Stat(filepath.Join(cgroup.Root, "cgroup.controllers")); err != nil {
		t.Skip("no cgroup v2 hierarchy is mounted")
	}
	base := fmt.Sprintf("/workload-test-%s", rand.Text())
	t.Cleanup(func() {
		if err := cgroup.Remove(base); err != nil {
			t.Error(err)
		}
	})
	return path.Join(base, "worker")
}

func openTestSocket(t *testing.T, cgroupPath string) *Socket {
	t.Helper()
	sock, err := newServer(t).Open(testBlueprint, testReplica, testWorker, cgroupPath)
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
	return filepath.Join(sock.Dir(), workload.SocketName)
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
	code, body := callFrom(t, sock, cgroup.Container(cg, "container"), workload.IdentityPath())
	if code != http.StatusOK {
		t.Fatalf("status = %d, want %d", code, http.StatusOK)
	}
	var got workload.Identity
	if err := codec.Decode(body, &got, workload.BodyFormat); err != nil {
		t.Fatal(err)
	}
	if got != testIdentity() {
		t.Errorf("identity = %+v, want %+v", got, testIdentity())
	}
}

func TestSocketRefusesOtherProcess(t *testing.T) {
	sock := openTestSocket(t, workerCgroup(t))
	checkError(t, get(t, socketPath(sock), workload.IdentityPath()), workload.ErrorCodeWorkerNotIdentified)
}

func TestSocketRefusesCompanionCgroup(t *testing.T) {
	sock := openTestSocket(t, workerCgroup(t))
	if code, _ := callFrom(t, sock, sock.cgroup, workload.IdentityPath()); code != http.StatusForbidden {
		t.Errorf("status = %d, want %d", code, http.StatusForbidden)
	}
}

func TestSocketCompanionCgroup(t *testing.T) {
	sock := openTestSocket(t, workerCgroup(t))
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/cgroup", sock.companion.Process.Pid))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.TrimSpace(string(data)), fmt.Sprintf("0::%s", sock.cgroup); got != want {
		t.Errorf("cgroup = %q, want %q", got, want)
	}
}

func TestSocketMount(t *testing.T) {
	sock := openTestSocket(t, workerCgroup(t))
	m := sock.Mount()
	if m.Destination != workload.SocketDir || m.Source != sock.Dir() {
		t.Errorf("Mount() = %+v, want %s mounted at %s", m, sock.Dir(), workload.SocketDir)
	}
}

func TestSocketCloseRemovesDirAndCgroup(t *testing.T) {
	cg := workerCgroup(t)
	sock, err := newServer(t).Open(testBlueprint, testReplica, testWorker, cg)
	if err != nil {
		t.Fatal(err)
	}
	if err := sock.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(sock.Dir()); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Stat(dir) = %v, want %v", err, os.ErrNotExist)
	}
	if _, err := os.Stat(filepath.Join(cgroup.Root, sock.cgroup)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Stat(cgroup) = %v, want %v", err, os.ErrNotExist)
	}
}
