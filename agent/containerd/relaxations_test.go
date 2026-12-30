package containerd

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/containerd/containerd/v2/pkg/oci"
	"github.com/opencontainers/runtime-spec/specs-go"

	"github.com/cruciblehq/crux/agent"
)

func relaxedSpec(t *testing.T, opts ...oci.SpecOpts) *specs.Spec {
	t.Helper()
	s := baselineSpec(t)
	for _, o := range opts {
		if err := o(context.Background(), nil, nil, s); err != nil {
			t.Fatalf("relaxation = %v", err)
		}
	}
	return s
}

func TestBuildCapabilitiesActOnlyInContainer(t *testing.T) {
	forbidden := []string{
		"CAP_AUDIT_WRITE", "CAP_BPF", "CAP_MKNOD", "CAP_NET_ADMIN", "CAP_NET_BIND_SERVICE",
		"CAP_NET_RAW", "CAP_SYS_ADMIN", "CAP_SYS_MODULE", "CAP_SYS_PTRACE",
	}
	for _, c := range buildCapabilities {
		if slices.Contains(forbidden, c) {
			t.Errorf("build has %s, which acts beyond the container", c)
		}
	}
}

func TestWithRequestedUser(t *testing.T) {
	s := relaxedSpec(t, withRequestedUser(agent.ExecOptions{User: "1000:2000"}))
	if s.Process.User.UID != 1000 || s.Process.User.GID != 2000 {
		t.Errorf("user = %d:%d, want 1000:2000", s.Process.User.UID, s.Process.User.GID)
	}
}

func TestWithRequestedUserNone(t *testing.T) {
	want := baselineSpec(t).Process.User
	if s := relaxedSpec(t, withRequestedUser(agent.ExecOptions{})); s.Process.User.UID != want.UID || s.Process.User.GID != want.GID {
		t.Errorf("user = %+v, want the baseline's %+v", s.Process.User, want)
	}
}

func TestWithInstanceNetwork(t *testing.T) {
	s := relaxedSpec(t, withInstanceNetwork())
	for _, ns := range s.Linux.Namespaces {
		if ns.Type == specs.NetworkNamespace {
			t.Errorf("namespaces = %v, want no network namespace of its own", s.Linux.Namespaces)
		}
	}
	if len(s.Mounts) != 1 || s.Mounts[0].Destination != resolvConfPath || s.Mounts[0].Source != resolvConfPath {
		t.Errorf("mounts = %+v, want the instance's %s", s.Mounts, resolvConfPath)
	}
}

func TestWithCapabilities(t *testing.T) {
	s := relaxedSpec(t, withCapabilities([]string{"CAP_CHOWN"}))
	caps := s.Process.Capabilities
	for name, set := range map[string][]string{"bounding": caps.Bounding, "effective": caps.Effective, "permitted": caps.Permitted} {
		if !slices.Equal(set, []string{"CAP_CHOWN"}) {
			t.Errorf("%s = %v, want [CAP_CHOWN]", name, set)
		}
	}
	if len(caps.Inheritable)+len(caps.Ambient) != 0 {
		t.Errorf("inheritable and ambient = %v %v, want none", caps.Inheritable, caps.Ambient)
	}
}

func TestWithSystemMountsInOrder(t *testing.T) {
	s := relaxedSpec(t, withSystemMounts([]specs.Mount{devMount, shmMount}))
	var got []string
	for _, m := range s.Mounts {
		got = append(got, m.Destination)
	}
	if !slices.Equal(got, []string{"/dev", "/dev/shm"}) {
		t.Errorf("mounts = %v, want [/dev /dev/shm]", got)
	}
}

func TestWithSystemMountsKeepsTable(t *testing.T) {
	s := relaxedSpec(t, withSystemMounts([]specs.Mount{devMount}))
	s.Mounts[0].Options[0] = "changed"
	if devMount.Options[0] == "changed" {
		t.Error("changing the spec's mount changed the table's")
	}
}

func TestWithWritableRoot(t *testing.T) {
	if s := relaxedSpec(t, withWritableRoot()); s.Root.Readonly {
		t.Error("Root.Readonly = true, want false")
	}
}

func TestWithSeccompAllowingOrdinaryCalls(t *testing.T) {
	sc := relaxedSpec(t, withSeccompAllowingOrdinaryCalls()).Linux.Seccomp
	if sc == nil || sc.DefaultAction != specs.ActErrno {
		t.Errorf("seccomp = %+v, want an allowlist that refuses every other call", sc)
	}
}

func TestWithMaskedProc(t *testing.T) {
	s := relaxedSpec(t, withMaskedProc())
	if len(s.Mounts) != 1 || s.Mounts[0].Destination != "/proc" {
		t.Errorf("mounts = %v, want only /proc", s.Mounts)
	}
	if !slices.Equal(s.Linux.ReadonlyPaths, []string{"/proc"}) {
		t.Errorf("read only paths = %v, want [/proc]", s.Linux.ReadonlyPaths)
	}
}

func testProcTree(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, dir := range []string{"1", "sys/kernel", "sys/vm", "bus"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range []string{"cpuinfo", "1/status", "sys/kernel/cap_last_cap", "sys/kernel/hostname", "sys/vm/swappiness"} {
		if err := os.WriteFile(filepath.Join(root, file), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("1", filepath.Join(root, "self")); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestProcMasksAllButKept(t *testing.T) {
	masked, err := procMasks(testProcTree(t))
	if err != nil {
		t.Fatalf("procMasks() = %v", err)
	}
	slices.Sort(masked)
	want := []string{"/proc/bus", "/proc/cpuinfo", "/proc/sys/kernel/hostname", "/proc/sys/vm"}
	if !slices.Equal(masked, want) {
		t.Errorf("masked = %v, want %v", masked, want)
	}
}

func TestProcMasksMissingRoot(t *testing.T) {
	masked, err := procMasks(filepath.Join(t.TempDir(), "missing"))
	if err != nil || masked != nil {
		t.Errorf("procMasks() = %v, %v, want nil, nil", masked, err)
	}
}

func TestWithReadableNewFiles(t *testing.T) {
	if u := relaxedSpec(t, withReadableNewFiles()).Process.User.Umask; u == nil || *u != relaxedUmask {
		t.Errorf("Umask = %v, want %#o", u, relaxedUmask)
	}
}

func TestWithoutQuotaRlimits(t *testing.T) {
	limits := relaxedSpec(t, withoutQuotaRlimits()).Process.Rlimits
	for _, l := range limits {
		if slices.Contains(relaxedRlimitTypes, l.Type) {
			t.Errorf("%s is set, want it lifted", l.Type)
		}
	}
	if len(limits) != len(baselineRlimitTypes)-len(relaxedRlimitTypes) {
		t.Errorf("rlimits = %d, want %d", len(limits), len(baselineRlimitTypes)-len(relaxedRlimitTypes))
	}
}

func TestWithoutCgroupQuotas(t *testing.T) {
	unified := relaxedSpec(t, withoutCgroupQuotas()).Linux.Resources.Unified
	for _, f := range relaxedCgroupFiles {
		if _, ok := unified[f]; ok {
			t.Errorf("%s is set, want it lifted", f)
		}
	}
	if unified["memory.swap.max"] != "0" {
		t.Errorf("memory.swap.max = %q, want 0", unified["memory.swap.max"])
	}
}

func TestResolvConfMount(t *testing.T) {
	m := (&Agent{resolvConf: "/run/crux/resolv.conf"}).resolvConfMount()
	if m.Destination != resolvConfPath || m.Source != "/run/crux/resolv.conf" || m.Type != "bind" {
		t.Errorf("resolvConfMount() = %+v, want /run/crux/resolv.conf bound at %s", m, resolvConfPath)
	}
}
