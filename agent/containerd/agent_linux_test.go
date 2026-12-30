//go:build linux

package containerd

import (
	"context"
	"crypto/rand"
	"debug/elf"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
	"golang.org/x/sys/unix"

	"github.com/cruciblehq/crux/agent/containerd/netns"
	"github.com/cruciblehq/crux/companion/supervisor"
)

// Set in the copy of the tests that runs in a network namespace of its own.
const isolatedNetworkEnv = "CRUX_TEST_ISOLATED_NETWORK"

// Where test images hold this test binary, which runs as their program.
const testProgramPath = "/crux-test"

// Argument that makes the test binary run as a worker, which waits to be
// stopped.
const testWorkerArg = "worker"

// Where there is no go command, such as on an instance, the cruxw program is
// built beforehand and passed with -cruxw.
var cruxwFlag = flag.String("cruxw", "", "path of the cruxw program; built with the go command when empty")

var (
	cruxwOnce   sync.Once
	cruxwPath   string
	cruxwOutput []byte
	cruxwError  error
)

// The test binary also runs inside test containers, as their shell or their
// worker. As root, the tests run again in a network namespace of their own,
// since an agent resets the firewall, forwarding, and links of the namespace
// it runs in.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "-c":
			os.Exit(runTestShell(os.Args[2:]))
		case testWorkerArg:
			os.Exit(waitToBeStopped())
		}
	}
	if os.Geteuid() == 0 && os.Getenv(isolatedNetworkEnv) == "" {
		os.Exit(runInIsolatedNetwork())
	}
	os.Exit(m.Run())
}

func runInIsolatedNetwork() int {
	cmd := exec.Command("/proc/self/exe", os.Args[1:]...)
	cmd.Env = append(os.Environ(), fmt.Sprintf("%s=1", isolatedNetworkEnv))
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Cloneflags: syscall.CLONE_NEWNET}
	err := cmd.Run()
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		return exitErr.ExitCode()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

// A shell for test containers, which runs one command: echo, write a file,
// cat a file, exit with a code, or wait to be stopped.
func runTestShell(args []string) int {
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "usage: -c <command>")
		return 2
	}
	fields := strings.Fields(args[0])
	if len(fields) == 0 {
		return 0
	}
	switch {
	case fields[0] == "echo":
		fmt.Println(strings.Join(fields[1:], " "))
		return 0
	case fields[0] == "write" && len(fields) == 3:
		return reportShellError(os.WriteFile(fields[1], []byte(fields[2]), 0o644))
	case fields[0] == "cat" && len(fields) == 2:
		data, err := os.ReadFile(fields[1])
		if err == nil {
			_, err = os.Stdout.Write(data)
		}
		return reportShellError(err)
	case fields[0] == "exit" && len(fields) == 2:
		code, err := strconv.Atoi(fields[1])
		if err != nil {
			return reportShellError(err)
		}
		return code
	case fields[0] == "wait":
		return waitToBeStopped()
	}
	fmt.Fprintf(os.Stderr, "unknown command %q\n", args[0])
	return 127
}

func reportShellError(err error) int {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

func waitToBeStopped() int {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM)
	defer stop()
	<-ctx.Done()
	return 0
}

// A dynamically linked test binary cannot run in a test container, whose image
// holds nothing else.
func requireStaticTestBinary(t *testing.T) {
	t.Helper()
	f, err := elf.Open("/proc/self/exe")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for _, p := range f.Progs {
		if p.Type == elf.PT_INTERP {
			t.Skip("the test binary is linked dynamically; build it with CGO_ENABLED=0 to run it in containers")
		}
	}
}

// An image that holds this test binary, which runs as a worker by default.
func programImageArchive(t *testing.T) []byte {
	t.Helper()
	requireStaticTestBinary(t)
	program, err := os.ReadFile("/proc/self/exe")
	if err != nil {
		t.Fatal(err)
	}
	files := []testFile{{name: strings.TrimPrefix(testProgramPath, "/"), mode: 0o755, data: program}}
	return testImageArchive(t, files, ocispec.ImageConfig{
		Entrypoint: []string{testProgramPath},
		Cmd:        []string{testWorkerArg},
	})
}

func cruxwProgram(t *testing.T) string {
	t.Helper()
	if *cruxwFlag != "" {
		return *cruxwFlag
	}
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Skip("building cruxw takes the go command; pass -cruxw with the path of a cruxw program")
	}
	cruxwOnce.Do(func() {
		cruxwPath, cruxwOutput, cruxwError = buildCruxw(goTool)
	})
	if cruxwError != nil {
		t.Fatalf("go build cruxw: %v\n%s", cruxwError, cruxwOutput)
	}
	return cruxwPath
}

// Companions run as users of their own, which must reach the program.
func buildCruxw(goTool string) (string, []byte, error) {
	dir, err := os.MkdirTemp("", "cruxw")
	if err != nil {
		return "", nil, err
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		return "", nil, err
	}
	out, err := exec.Command(goTool, "build", "-o", dir, "github.com/cruciblehq/crux/cmd/cruxw").CombinedOutput()
	return filepath.Join(dir, "cruxw"), out, err
}

// A configuration with directories of the test's own, which the test removes.
func testAgentConfig(t *testing.T) Config {
	t.Helper()
	if os.Getenv(isolatedNetworkEnv) == "" {
		t.Skip("opening an agent changes the network it runs in, so it runs only as root, in a network namespace of the test's own")
	}
	if _, err := os.Stat(DefaultContainerdSocket); err != nil {
		t.Skip("containerd is not running on this machine")
	}
	// Socket paths are limited to about 100 bytes, which t.TempDir can exceed.
	dir, err := os.MkdirTemp("/tmp", "crux")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	cfg := Config{
		ContainerdSocket: DefaultContainerdSocket,
		Namespace:        fmt.Sprintf("crux-test-%s", strings.ToLower(rand.Text())),
		StateDir:         filepath.Join(dir, "state"),
		RuntimeDir:       filepath.Join(dir, "run"),
		LocalResources:   true,
	}
	t.Cleanup(func() {
		unmountNamespaceDir(t, filepath.Join(cfg.RuntimeDir, netnsDirName))
	})
	return cfg
}

func unmountNamespaceDir(t *testing.T, dir string) {
	t.Helper()
	if _, err := os.Stat(dir); err != nil {
		return
	}
	if err := netns.DeleteAll(dir); err != nil {
		t.Errorf("DeleteAll() = %v", err)
	}
	if err := unix.Unmount(dir, unix.MNT_DETACH); err != nil {
		t.Errorf("Unmount() = %v", err)
	}
}

// Opens an agent with cfg, which deletes what it created when the test ends,
// unless it was closed before.
func openTestAgent(t *testing.T, cfg Config) *Agent {
	t.Helper()
	sockets, err := supervisor.OpenConnector(filepath.Join(cfg.RuntimeDir, "sockets"), cruxwProgram(t), nil)
	if err != nil {
		t.Fatalf("OpenConnector() = %v", err)
	}
	a, err := Open(cfg, sockets)
	if err != nil {
		t.Fatalf("Open() = %v", err)
	}
	t.Cleanup(func() {
		deleteTestAgentState(t, a)
	})
	return a
}

func testOpenAgent(t *testing.T) *Agent {
	t.Helper()
	return openTestAgent(t, testAgentConfig(t))
}

func deleteTestAgentState(t *testing.T, a *Agent) {
	t.Helper()
	if a.closed.Load() {
		return
	}
	ctx := context.Background()
	for _, b := range a.allBlueprints() {
		if a.isRunning(b) {
			if err := a.StopBlueprint(ctx, b.id); err != nil {
				t.Errorf("StopBlueprint() = %v", err)
			}
		}
	}
	if err := a.pruneBlueprintNamespaces(ctx, nil); err != nil {
		t.Errorf("pruneBlueprintNamespaces() = %v", err)
	}
	if err := a.deleteBlueprintNamespace(ctx, a.namespace); err != nil {
		t.Errorf("deleteBlueprintNamespace() = %v", err)
	}
	if err := a.Close(); err != nil {
		t.Errorf("Close() = %v", err)
	}
}
