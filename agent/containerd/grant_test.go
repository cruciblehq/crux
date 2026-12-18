package containerd

import (
	"context"
	"slices"
	"testing"

	"github.com/opencontainers/runtime-spec/specs-go"

	"github.com/cruciblehq/crux/agent"
)

func TestProfileGrantsCoverEveryProfile(t *testing.T) {
	for _, p := range []agent.Profile{agent.ProfileNone, agent.ProfileBuild} {
		if _, ok := profileGrants[p]; !ok {
			t.Errorf("profile %q has no grants", p)
		}
	}
}

func TestProfileNoneGrantsNothing(t *testing.T) {
	if opts := profileGrants[agent.ProfileNone].specOpts(); len(opts) != 0 {
		t.Errorf("options = %d, want none", len(opts))
	}
}

func TestProfileBuildGrantsNoInstanceCapability(t *testing.T) {
	forbidden := []string{
		"CAP_AUDIT_WRITE", "CAP_BPF", "CAP_MKNOD", "CAP_NET_ADMIN", "CAP_NET_BIND_SERVICE",
		"CAP_NET_RAW", "CAP_SYS_ADMIN", "CAP_SYS_MODULE", "CAP_SYS_PTRACE",
	}
	for _, c := range profileGrants[agent.ProfileBuild].capabilities {
		if slices.Contains(forbidden, c) {
			t.Errorf("build grants %s, which acts beyond the container", c)
		}
	}
}

func TestProfileBuildGrants(t *testing.T) {
	g := profileGrants[agent.ProfileBuild]
	if !g.hostNetwork || !g.writableRoot || len(g.mounts) != 3 || len(g.capabilities) != 10 {
		t.Errorf("build = %+v, want the instance's network, a writable root, 3 mounts, and 10 capabilities", g)
	}
}

func TestWithCapabilities(t *testing.T) {
	s := baselineSpec(t)
	if err := withCapabilities([]string{"CAP_CHOWN"})(context.Background(), nil, nil, s); err != nil {
		t.Fatalf("withCapabilities() = %v", err)
	}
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
	s := baselineSpec(t)
	if err := withSystemMounts([]specs.Mount{devMount, shmMount})(context.Background(), nil, nil, s); err != nil {
		t.Fatalf("withSystemMounts() = %v", err)
	}
	var got []string
	for _, m := range s.Mounts {
		got = append(got, m.Destination)
	}
	if !slices.Equal(got, []string{"/dev", "/dev/shm"}) {
		t.Errorf("mounts = %v, want [/dev /dev/shm]", got)
	}
}

func TestWithSystemMountsKeepsTable(t *testing.T) {
	s := baselineSpec(t)
	if err := withSystemMounts([]specs.Mount{devMount})(context.Background(), nil, nil, s); err != nil {
		t.Fatalf("withSystemMounts() = %v", err)
	}
	s.Mounts[0].Options[0] = "changed"
	if devMount.Options[0] == "changed" {
		t.Error("changing the spec's mount changed the table's")
	}
}

func TestWithWritableRoot(t *testing.T) {
	s := baselineSpec(t)
	if err := withWritableRoot()(context.Background(), nil, nil, s); err != nil {
		t.Fatalf("withWritableRoot() = %v", err)
	}
	if s.Root.Readonly {
		t.Error("Root.Readonly = true, want false")
	}
}
