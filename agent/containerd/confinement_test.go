package containerd

import (
	"errors"
	"testing"

	"github.com/opencontainers/runtime-spec/specs-go"

	"github.com/cruciblehq/crux/agent"
)

func infoWithSpec(spec specs.Spec) agent.BlueprintInfo {
	info := testInfo()
	for id, s := range info.Slices {
		s.Replicas[0].Workers[0].Spec.OCI = spec
		info.Slices[id] = s
	}
	return info
}

func bindMount(source string) specs.Mount {
	return specs.Mount{
		Destination: "/mnt",
		Type:        "bind",
		Source:      source,
	}
}

func TestCheckConfinement(t *testing.T) {
	spec := specs.Spec{
		Mounts: []specs.Mount{bindMount("/srv/data")},
	}
	if err := testAgent(t).checkConfinement(infoWithSpec(spec)); err != nil {
		t.Errorf("checkConfinement() = %v, want nil", err)
	}
}

func TestCheckConfinement_ContainerdSocket(t *testing.T) {
	spec := specs.Spec{
		Mounts: []specs.Mount{bindMount("/run/containerd/containerd.sock")},
	}
	if err := testAgent(t).checkConfinement(infoWithSpec(spec)); !errors.Is(err, agent.ErrInvalidBlueprintInfo) {
		t.Errorf("checkConfinement() = %v, want %v", err, agent.ErrInvalidBlueprintInfo)
	}
}

func TestCheckConfinement_ParentOfState(t *testing.T) {
	spec := specs.Spec{
		Mounts: []specs.Mount{bindMount("/var")},
	}
	if err := testAgent(t).checkConfinement(infoWithSpec(spec)); !errors.Is(err, agent.ErrInvalidBlueprintInfo) {
		t.Errorf("checkConfinement() = %v, want %v, since /var holds /var/lib/containerd", err, agent.ErrInvalidBlueprintInfo)
	}
}

func TestCheckConfinement_StateDir(t *testing.T) {
	a := testAgent(t)
	spec := specs.Spec{
		Mounts: []specs.Mount{bindMount(a.stateDir)},
	}
	if err := a.checkConfinement(infoWithSpec(spec)); !errors.Is(err, agent.ErrInvalidBlueprintInfo) {
		t.Errorf("checkConfinement() = %v, want %v", err, agent.ErrInvalidBlueprintInfo)
	}
}

func TestCheckConfinement_EscapeCapability(t *testing.T) {
	spec := specs.Spec{
		Process: &specs.Process{
			Capabilities: &specs.LinuxCapabilities{
				Bounding: []string{"CAP_NET_BIND_SERVICE", "CAP_SYS_ADMIN"},
			},
		},
	}
	if err := testAgent(t).checkConfinement(infoWithSpec(spec)); !errors.Is(err, agent.ErrInvalidBlueprintInfo) {
		t.Errorf("checkConfinement() = %v, want %v", err, agent.ErrInvalidBlueprintInfo)
	}
}

func TestOverlaps(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"/run/containerd", "/run/containerd", true},
		{"/run/containerd/containerd.sock", "/run/containerd", true},
		{"/run", "/run/containerd", true},
		{"/", "/run/containerd", true},
		{"/run/containerd2", "/run/containerd", false},
		{"/srv/data", "/run/containerd", false},
	}
	for _, c := range cases {
		if got := overlaps(c.a, c.b); got != c.want {
			t.Errorf("overlaps(%q, %q) = %t, want %t", c.a, c.b, got, c.want)
		}
	}
}
