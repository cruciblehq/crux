//go:build linux

package netns

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

func requireRoot(t *testing.T) {
	t.Helper()
	if os.Geteuid() != 0 {
		t.Skip("creating a network namespace takes root")
	}
}

func resetDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := ResetDir(dir); err != nil {
		t.Fatalf("ResetDir() = %v", err)
	}
	t.Cleanup(func() {
		if err := RemoveAll(dir); err != nil {
			t.Errorf("RemoveAll() = %v", err)
		}
		if err := unix.Unmount(dir, unix.MNT_DETACH); err != nil {
			t.Errorf("Unmount() = %v", err)
		}
	})
	return dir
}

func inode(t *testing.T, path string) uint64 {
	t.Helper()
	var st unix.Stat_t
	if err := unix.Stat(path, &st); err != nil {
		t.Fatalf("Stat(%s) = %v", path, err)
	}
	return st.Ino
}

func loopbackFlags(t *testing.T, path string) uint16 {
	t.Helper()
	var flags uint16
	inNamespace(t, path, func() error {
		var err error
		flags, err = readLoopback()
		return err
	})
	return flags
}

func sysctlValue(t *testing.T, path, name string) string {
	t.Helper()
	var value []byte
	inNamespace(t, path, func() error {
		var err error
		value, err = os.ReadFile(filepath.Join(sysctlDir, name))
		return err
	})
	return strings.TrimSpace(string(value))
}

func inNamespace(t *testing.T, path string, fn func() error) {
	t.Helper()
	errs := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		errs <- joinAndRun(path, fn)
	}()
	if err := <-errs; err != nil {
		t.Fatalf("running in the namespace = %v", err)
	}
}

func joinAndRun(path string, fn func() error) error {
	own, err := unix.Open(threadNamespace, unix.O_RDONLY|unix.O_CLOEXEC, 0)
	if err != nil {
		return err
	}
	defer unix.Close(own)
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_CLOEXEC, 0)
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	if err := unix.Setns(fd, unix.CLONE_NEWNET); err != nil {
		return err
	}
	err = fn()
	// A thread that cannot move back stays locked, so no other goroutine runs on it.
	if err := unix.Setns(own, unix.CLONE_NEWNET); err != nil {
		return err
	}
	runtime.UnlockOSThread()
	return err
}

func readLoopback() (uint16, error) {
	sock, err := unix.Socket(unix.AF_INET6, unix.SOCK_DGRAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return 0, err
	}
	defer unix.Close(sock)
	ifr, err := unix.NewIfreq(loopback)
	if err != nil {
		return 0, err
	}
	if err := unix.IoctlIfreq(sock, unix.SIOCGIFFLAGS, ifr); err != nil {
		return 0, err
	}
	return ifr.Uint16(), nil
}

func TestCreateMakesNewNamespace(t *testing.T) {
	requireRoot(t)
	path := filepath.Join(resetDir(t), "a")
	if err := Create(path); err != nil {
		t.Fatalf("Create() = %v", err)
	}
	if inode(t, path) == inode(t, "/proc/self/ns/net") {
		t.Error("namespace = the test's namespace, want a new one")
	}
}

func TestCreateMakesDistinctNamespaces(t *testing.T) {
	requireRoot(t)
	dir := resetDir(t)
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	if err := Create(a); err != nil {
		t.Fatalf("Create(a) = %v", err)
	}
	if err := Create(b); err != nil {
		t.Fatalf("Create(b) = %v", err)
	}
	if inode(t, a) == inode(t, b) {
		t.Error("namespace of b = namespace of a, want distinct")
	}
}

func TestCreateLeavesTestNamespace(t *testing.T) {
	requireRoot(t)
	dir := resetDir(t)
	before := inode(t, "/proc/self/ns/net")
	// Enough namespaces that some are likely created on the main thread, which Go never ends.
	for i := range runtime.NumCPU() * 4 {
		if err := Create(filepath.Join(dir, strconv.Itoa(i))); err != nil {
			t.Fatalf("Create() = %v", err)
		}
	}
	if after := inode(t, "/proc/self/ns/net"); after != before {
		t.Errorf("namespace of the main thread = %d, want %d", after, before)
	}
}

func TestCreateLeavesLoopbackDown(t *testing.T) {
	requireRoot(t)
	path := filepath.Join(resetDir(t), "a")
	if err := Create(path); err != nil {
		t.Fatalf("Create() = %v", err)
	}
	if flags := loopbackFlags(t, path); flags&unix.IFF_UP != 0 {
		t.Errorf("loopback flags = %#x, want no IFF_UP", flags)
	}
}

func TestEnableLoopback(t *testing.T) {
	requireRoot(t)
	path := filepath.Join(resetDir(t), "a")
	if err := Create(path); err != nil {
		t.Fatalf("Create() = %v", err)
	}
	if err := EnableLoopback(path); err != nil {
		t.Fatalf("EnableLoopback() = %v", err)
	}
	if flags := loopbackFlags(t, path); flags&unix.IFF_UP == 0 {
		t.Errorf("loopback flags = %#x, want IFF_UP", flags)
	}
}

func TestWriteSysctl(t *testing.T) {
	requireRoot(t)
	path := filepath.Join(resetDir(t), "a")
	if err := Create(path); err != nil {
		t.Fatalf("Create() = %v", err)
	}
	const name = "net/ipv4/ip_unprivileged_port_start"
	before := sysctlValue(t, "/proc/self/ns/net", name)
	if err := WriteSysctl(path, name, "0"); err != nil {
		t.Fatalf("WriteSysctl() = %v", err)
	}
	if got := sysctlValue(t, path, name); got != "0" {
		t.Errorf("%s in the namespace = %q, want %q", name, got, "0")
	}
	if got := sysctlValue(t, "/proc/self/ns/net", name); got != before {
		t.Errorf("%s of the test = %q, want %q", name, got, before)
	}
}

func TestEnableForwarding(t *testing.T) {
	requireRoot(t)
	path := filepath.Join(resetDir(t), "a")
	if err := Create(path); err != nil {
		t.Fatalf("Create() = %v", err)
	}
	inNamespace(t, path, EnableForwarding)
	if got := sysctlValue(t, path, "net/ipv6/conf/all/forwarding"); got != "1" {
		t.Errorf("all/forwarding = %q, want %q", got, "1")
	}
	if got := sysctlValue(t, path, "net/ipv6/conf/default/accept_ra"); got != "2" {
		t.Errorf("default/accept_ra = %q, want %q", got, "2")
	}
}

func TestWriteSysctlMissingSetting(t *testing.T) {
	requireRoot(t)
	path := filepath.Join(resetDir(t), "a")
	if err := Create(path); err != nil {
		t.Fatalf("Create() = %v", err)
	}
	if err := WriteSysctl(path, "net/ipv4/missing", "0"); err == nil {
		t.Error("WriteSysctl() = nil, want an error")
	}
}

func TestEnableLoopbackLeavesTestNamespace(t *testing.T) {
	requireRoot(t)
	dir := resetDir(t)
	before := inode(t, "/proc/self/ns/net")
	for i := range runtime.NumCPU() * 4 {
		path := filepath.Join(dir, strconv.Itoa(i))
		if err := Create(path); err != nil {
			t.Fatalf("Create() = %v", err)
		}
		if err := EnableLoopback(path); err != nil {
			t.Fatalf("EnableLoopback() = %v", err)
		}
	}
	if after := inode(t, "/proc/self/ns/net"); after != before {
		t.Errorf("namespace of the main thread = %d, want %d", after, before)
	}
}

func TestCreateExistingFails(t *testing.T) {
	requireRoot(t)
	path := filepath.Join(resetDir(t), "a")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Create(path); err == nil {
		t.Fatal("Create() = nil, want an error")
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("Stat() = %v, want the file kept", err)
	}
}

func TestRemove(t *testing.T) {
	requireRoot(t)
	path := filepath.Join(resetDir(t), "a")
	if err := Create(path); err != nil {
		t.Fatalf("Create() = %v", err)
	}
	if err := Remove(path); err != nil {
		t.Fatalf("Remove() = %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Stat() = %v, want %v", err, os.ErrNotExist)
	}
}

func TestRemoveMissing(t *testing.T) {
	requireRoot(t)
	if err := Remove(filepath.Join(t.TempDir(), "a")); err != nil {
		t.Errorf("Remove() = %v, want nil", err)
	}
}

func TestRemoveUnmountedFile(t *testing.T) {
	requireRoot(t)
	path := filepath.Join(t.TempDir(), "a")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Remove(path); err != nil {
		t.Fatalf("Remove() = %v, want nil", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Stat() = %v, want %v", err, os.ErrNotExist)
	}
}

func TestRemoveAll(t *testing.T) {
	requireRoot(t)
	dir := resetDir(t)
	for _, name := range []string{"a", "b"} {
		if err := Create(filepath.Join(dir, name)); err != nil {
			t.Fatalf("Create(%s) = %v", name, err)
		}
	}
	if err := RemoveAll(dir); err != nil {
		t.Fatalf("RemoveAll() = %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("entries = %d, want 0", len(entries))
	}
}

func TestRemoveAllMissingDir(t *testing.T) {
	if err := RemoveAll(filepath.Join(t.TempDir(), "missing")); err != nil {
		t.Errorf("RemoveAll() = %v, want nil", err)
	}
}

func TestCreateMountsOnce(t *testing.T) {
	requireRoot(t)
	path := filepath.Join(resetDir(t), "a")
	if err := Create(path); err != nil {
		t.Fatalf("Create() = %v", err)
	}
	info, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		t.Fatal(err)
	}
	mounts := 0
	for line := range strings.Lines(string(info)) {
		// The mount point is the fifth field. Paths of t.TempDir have no spaces to escape.
		if fields := strings.Fields(line); len(fields) > 4 && fields[4] == path {
			mounts++
		}
	}
	if mounts != 1 {
		t.Errorf("mounts of the namespace = %d, want 1", mounts)
	}
}

func TestResetDirRemovesNamespaces(t *testing.T) {
	requireRoot(t)
	dir := resetDir(t)
	if err := Create(filepath.Join(dir, "a")); err != nil {
		t.Fatalf("Create() = %v", err)
	}
	if err := ResetDir(dir); err != nil {
		t.Fatalf("ResetDir() = %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("entries = %d, want 0", len(entries))
	}
}

func TestResetDirTwice(t *testing.T) {
	requireRoot(t)
	dir := resetDir(t)
	if err := ResetDir(dir); err != nil {
		t.Errorf("ResetDir() again = %v, want nil", err)
	}
}
