package containerd

import (
	"context"
	"slices"
	"testing"

	"github.com/cruciblehq/crux/agent"
)

func TestWithCapabilities(t *testing.T) {
	s := baselineSpec(t)
	if err := withCapabilities([]agent.Capability{agent.CapabilityChown})(context.Background(), nil, nil, s); err != nil {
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
	if err := withSystemMounts([]agent.SystemMount{agent.SystemMountShm, agent.SystemMountDev})(context.Background(), nil, nil, s); err != nil {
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

func TestWithWritableRoot(t *testing.T) {
	s := baselineSpec(t)
	if err := withWritableRoot()(context.Background(), nil, nil, s); err != nil {
		t.Fatalf("withWritableRoot() = %v", err)
	}
	if s.Root.Readonly {
		t.Error("Root.Readonly = true, want false")
	}
}
