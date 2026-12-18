package containerd

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/containerd/containerd/v2/pkg/oci"
	"github.com/opencontainers/runtime-spec/specs-go"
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
