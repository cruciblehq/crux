package containerd

import (
	"errors"
	"net/netip"
	"testing"

	"github.com/cruciblehq/crux/manifest/bundle"
)

func TestProfilesCoverEveryProfile(t *testing.T) {
	for _, p := range []bundle.Profile{bundle.ProfileNone, bundle.ProfileBuild, bundle.ProfileWorker} {
		if profiles[p] == nil {
			t.Errorf("profile %q has no relaxations", p)
		}
	}
}

func TestProfileNoneRelaxesNothing(t *testing.T) {
	rel, err := profileNone(nil, nil, placement{})
	if err != nil {
		t.Fatalf("profileNone() = %v", err)
	}
	if rel.spec != nil || rel.network != nil || rel.concessions != nil {
		t.Errorf("relaxations = %+v, want none", rel)
	}
}

func TestProfileBuildRelaxesOnlySpec(t *testing.T) {
	rel, err := profileBuild(nil, nil, placement{})
	if err != nil {
		t.Fatalf("profileBuild() = %v", err)
	}
	if rel.spec == nil {
		t.Error("spec = nil, want the build's relaxations")
	}
	if rel.network != nil || rel.concessions != nil {
		t.Errorf("relaxations = %+v, want the network and the instance left alone", rel)
	}
}

func TestProfileWorker(t *testing.T) {
	a := &Agent{
		forwarding:       newForwarding(),
		boundConnections: newBoundConnections(),
	}
	subnet := netip.MustParsePrefix("fd12:3456:789a:1::/64")
	pl := placement{
		b:  &blueprint{subnet: subnet},
		rp: &replica{desc: bundle.Replica{Service: "api"}},
		w:  &station{},
	}
	rel, err := profileWorker(a, nil, pl)
	if err != nil {
		t.Fatalf("profileWorker() = %v", err)
	}
	if len(rel.network) != 4 {
		t.Errorf("network = %d options, want 4", len(rel.network))
	}
	if len(rel.concessions) != 2 || rel.concessions[0] != a.forwarding || rel.concessions[1] != a.boundConnections {
		t.Errorf("concessions = %v, want forwarding and bound connections", rel.concessions)
	}
}

func TestProfileWorkerRefusesNoWorker(t *testing.T) {
	_, err := profileWorker(nil, nil, placement{})
	if !errors.Is(err, bundle.ErrInvalidProfile) {
		t.Errorf("profileWorker() = %v, want %v", err, bundle.ErrInvalidProfile)
	}
}
