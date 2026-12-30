package containerd

import (
	"context"
	"slices"
	"testing"

	"github.com/opencontainers/runtime-spec/specs-go"
)

func baselineSpec(t *testing.T) *specs.Spec {
	t.Helper()
	var s specs.Spec
	if err := withNothingAllowed()(context.Background(), nil, nil, &s); err != nil {
		t.Fatalf("withNothingAllowed() = %v", err)
	}
	return &s
}

func TestBaselineMountsNothing(t *testing.T) {
	s := baselineSpec(t)
	if len(s.Mounts) != 0 {
		t.Errorf("mounts = %v, want none", s.Mounts)
	}
	if len(s.Linux.MaskedPaths)+len(s.Linux.ReadonlyPaths) != 0 {
		t.Errorf("masked and read only paths = %v %v, want none", s.Linux.MaskedPaths, s.Linux.ReadonlyPaths)
	}
}

func TestBaselineRootIsReadOnly(t *testing.T) {
	if !baselineSpec(t).Root.Readonly {
		t.Error("Root.Readonly = false, want true")
	}
}

func TestBaselineUserIsOverflow(t *testing.T) {
	u := baselineSpec(t).Process.User
	uid, gid, err := overflowUserAndGroup()
	if err != nil {
		t.Fatal(err)
	}
	if u.UID != uid || u.GID != gid {
		t.Errorf("user = %d:%d, want %d:%d", u.UID, u.GID, uid, gid)
	}
	if len(u.AdditionalGids) != 0 {
		t.Errorf("AdditionalGids = %v, want none", u.AdditionalGids)
	}
	if u.Umask == nil || *u.Umask != umaskNone {
		t.Errorf("Umask = %v, want %#o", u.Umask, umaskNone)
	}
}

func TestBaselineGrantsNoCapabilities(t *testing.T) {
	caps := baselineSpec(t).Process.Capabilities
	if n := len(caps.Bounding) + len(caps.Effective) + len(caps.Permitted) + len(caps.Inheritable) + len(caps.Ambient); n != 0 {
		t.Errorf("capabilities = %d, want 0", n)
	}
}

func TestBaselineSetsNoNewPrivileges(t *testing.T) {
	if !baselineSpec(t).Process.NoNewPrivileges {
		t.Error("NoNewPrivileges = false, want true")
	}
}

func TestBaselineSeccompKillsEveryCall(t *testing.T) {
	sc := baselineSpec(t).Linux.Seccomp
	if sc == nil || sc.DefaultAction != specs.ActKillProcess || len(sc.Syscalls) != 0 {
		t.Errorf("seccomp = %+v, want kill on every syscall", sc)
	}
}

func TestBaselineNamespaces(t *testing.T) {
	var types []specs.LinuxNamespaceType
	for _, ns := range baselineSpec(t).Linux.Namespaces {
		if ns.Path != "" {
			t.Errorf("namespace %s has path %q, want a new one", ns.Type, ns.Path)
		}
		types = append(types, ns.Type)
	}
	for _, want := range []specs.LinuxNamespaceType{specs.PIDNamespace, specs.IPCNamespace, specs.UTSNamespace, specs.MountNamespace, specs.CgroupNamespace, specs.NetworkNamespace, specs.TimeNamespace, specs.UserNamespace} {
		if !slices.Contains(types, want) {
			t.Errorf("namespaces = %v, want %s", types, want)
		}
	}
}

func TestBaselineMapsNoID(t *testing.T) {
	l := baselineSpec(t).Linux
	if len(l.UIDMappings)+len(l.GIDMappings) != 0 {
		t.Errorf("ID mappings = %v %v, want none", l.UIDMappings, l.GIDMappings)
	}
}

func TestBaselineHidesHostname(t *testing.T) {
	if h := baselineSpec(t).Hostname; h != baselineHostname {
		t.Errorf("Hostname = %q, want %q", h, baselineHostname)
	}
}

func TestBaselineLowestPriority(t *testing.T) {
	p := baselineSpec(t).Process
	if p.Scheduler == nil || p.Scheduler.Policy != specs.SchedIdle {
		t.Errorf("Scheduler = %+v, want %s", p.Scheduler, specs.SchedIdle)
	}
	if p.IOPriority == nil || p.IOPriority.Class != specs.IOPRIO_CLASS_IDLE {
		t.Errorf("IOPriority = %+v, want %s", p.IOPriority, specs.IOPRIO_CLASS_IDLE)
	}
	if p.OOMScoreAdj == nil || *p.OOMScoreAdj != oomScoreKillFirst {
		t.Errorf("OOMScoreAdj = %v, want %d", p.OOMScoreAdj, oomScoreKillFirst)
	}
}

func TestBaselineDeniesEveryRlimit(t *testing.T) {
	limits := baselineSpec(t).Process.Rlimits
	if len(limits) != len(baselineRlimitTypes) {
		t.Fatalf("rlimits = %d, want %d", len(limits), len(baselineRlimitTypes))
	}
	for _, l := range limits {
		if l.Hard != 0 || l.Soft != 0 {
			t.Errorf("%s = %d/%d, want 0/0", l.Type, l.Soft, l.Hard)
		}
	}
}

func TestBaselineDeniesDevices(t *testing.T) {
	devices := baselineSpec(t).Linux.Resources.Devices
	if len(devices) != 1 || devices[0].Allow || devices[0].Access != "rwm" {
		t.Errorf("device rules = %+v, want one rule that denies every device", devices)
	}
}

func TestBaselineCgroupFiles(t *testing.T) {
	unified := baselineSpec(t).Linux.Resources.Unified
	for f, want := range baselineCgroupFiles {
		if unified[f] != want {
			t.Errorf("%s = %q, want %q", f, unified[f], want)
		}
	}
	unified["memory.max"] = "changed"
	if baselineCgroupFiles["memory.max"] == "changed" {
		t.Error("baselineCgroupFiles changed through a spec, want a copy in each spec")
	}
}

func TestBaselineSysctls(t *testing.T) {
	sysctl := baselineSpec(t).Linux.Sysctl
	for k, want := range baselineSysctls {
		if sysctl[k] != want {
			t.Errorf("%s = %q, want %q", k, sysctl[k], want)
		}
	}
}

func TestBaselineRootIsPrivate(t *testing.T) {
	if p := baselineSpec(t).Linux.RootfsPropagation; p != rootfsPrivate {
		t.Errorf("RootfsPropagation = %q, want %q", p, rootfsPrivate)
	}
}

func TestHugepageSize(t *testing.T) {
	cases := map[string]string{
		"hugepages-64kB":      "64KB",
		"hugepages-2048kB":    "2MB",
		"hugepages-32768kB":   "32MB",
		"hugepages-1048576kB": "1GB",
	}
	for name, want := range cases {
		if got, ok := hugepageSize(name); !ok || got != want {
			t.Errorf("hugepageSize(%q) = %q, %v, want %q, true", name, got, ok, want)
		}
	}
}

func TestHugepageSizeRejectsOtherNames(t *testing.T) {
	for _, name := range []string{"hugepages-kB", "hugepages-2048", "huge-2048kB", "hugepages-0kB"} {
		if _, ok := hugepageSize(name); ok {
			t.Errorf("hugepageSize(%q) = true, want false", name)
		}
	}
}
