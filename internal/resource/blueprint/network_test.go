package blueprint

import (
	"testing"

	"github.com/cruciblehq/crux/spec/manifest"
)

func TestDeriveNetworks(t *testing.T) {
	spec := manifest.ContainerSpec{Network: manifest.Network{
		Ingress: []manifest.IngressRule{
			{Protocol: "tcp", Port: 8080},
		},
		Egress: []manifest.EgressRule{
			{Protocol: "tcp", Port: 443, Destination: "api.example.com"},
		},
	}}
	p := &manifest.Plan{
		Infrastructure: manifest.Infrastructure{
			Compute: map[string]manifest.Compute{
				"c1": {},
				"c2": {},
			},
		},
		Slices: map[string]manifest.Slice{
			"s1": {Compute: "c1", Replicas: []manifest.Replica{{Workers: []manifest.Worker{{Name: "main", Spec: spec}}}}},
			"s2": {Compute: "c2", Replicas: []manifest.Replica{{Workers: []manifest.Worker{{Name: "main"}}}}},
		},
	}

	deriveNetworks(p)

	if len(p.Infrastructure.Networks) != 2 {
		t.Fatalf("derived networks = %d, want 2", len(p.Infrastructure.Networks))
	}

	c1 := p.Infrastructure.Networks["c1"]
	if len(c1.Ingress) != 1 || c1.Ingress[0].Port != 8080 {
		t.Errorf("c1 ingress = %+v, want one rule on port 8080", c1.Ingress)
	}
	if len(c1.Egress) != 1 || c1.Egress[0].Destination != "api.example.com" {
		t.Errorf("c1 egress = %+v, want one rule to api.example.com", c1.Egress)
	}

	// c2's worker declares no network, so it keeps the deny-all baseline.
	c2 := p.Infrastructure.Networks["c2"]
	if len(c2.Ingress) != 0 || len(c2.Egress) != 0 {
		t.Errorf("c2 network = %+v, want empty deny-all baseline", c2)
	}
}

func TestMergeIngress(t *testing.T) {
	var n manifest.Network
	rule := manifest.IngressRule{
		Protocol: "tcp",
		Port:     443,
		Source:   "*",
	}

	mergeIngress(&n, rule)
	mergeIngress(&n, rule) // duplicate, must be ignored
	if len(n.Ingress) != 1 {
		t.Fatalf("after duplicate merge, len = %d, want 1", len(n.Ingress))
	}

	mergeIngress(&n, manifest.IngressRule{
		Protocol: "tcp",
		Port:     80,
		Source:   "*",
	})
	if len(n.Ingress) != 2 {
		t.Fatalf("after distinct merge, len = %d, want 2", len(n.Ingress))
	}
}

func TestMergeEgress(t *testing.T) {
	var n manifest.Network
	rule := manifest.EgressRule{
		Protocol:    "tcp",
		Port:        443,
		Destination: "api.example.com",
	}

	mergeEgress(&n, rule)
	mergeEgress(&n, rule) // duplicate, must be ignored
	if len(n.Egress) != 1 {
		t.Fatalf("after duplicate merge, len = %d, want 1", len(n.Egress))
	}

	mergeEgress(&n, manifest.EgressRule{
		Protocol:    "tcp",
		Port:        443,
		Destination: "db.example.com",
	})
	if len(n.Egress) != 2 {
		t.Fatalf("after distinct merge, len = %d, want 2", len(n.Egress))
	}
}
