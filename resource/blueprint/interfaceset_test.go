package blueprint

import (
	"context"
	"errors"
	"testing"

	"github.com/cruciblehq/crux/manifest"
)

func postgresInterface() interfaceSet {
	return interfaceSet{
		"crucible/postgres-interface 0.2.0": {
			Ingress: manifest.Ingress{
				"sql": {Number: 5432, Protocol: manifest.ProtocolTCP},
			},
		},
	}
}

func TestInterfaceSetServiceIngress(t *testing.T) {
	cfg := &manifest.Service{
		Implements: []string{"crucible/postgres-interface 0.2.0"},
		Ingress: manifest.Ingress{
			"metrics": {Number: 9187, Protocol: manifest.ProtocolTCP},
		},
	}
	// The interface is already in the set, so nothing is pulled from the unreachable registry.
	got, err := postgresInterface().serviceIngress(context.Background(), unreachableSource(t), "db", cfg)
	if err != nil {
		t.Fatalf("serviceIngress() = %v", err)
	}
	if len(got) != 2 || got["sql"].Number != 5432 || got["metrics"].Number != 9187 {
		t.Errorf("serviceIngress() = %v, want sql and metrics", got)
	}
}

func TestInterfaceSetServiceIngressRedeclared(t *testing.T) {
	cfg := &manifest.Service{
		Implements: []string{"crucible/postgres-interface 0.2.0"},
		Ingress: manifest.Ingress{
			"sql": {Number: 5432, Protocol: manifest.ProtocolTCP},
		},
	}
	_, err := postgresInterface().serviceIngress(context.Background(), unreachableSource(t), "db", cfg)
	if !errors.Is(err, ErrBuildPlan) || !errors.Is(err, manifest.ErrInvalidIngress) {
		t.Errorf("serviceIngress() = %v, want %v and %v", err, ErrBuildPlan, manifest.ErrInvalidIngress)
	}
}

func TestInterfaceSetServiceIngressInterfaceUnreachable(t *testing.T) {
	cfg := &manifest.Service{
		Implements: []string{"crucible/postgres-interface 0.2.0"},
	}
	_, err := interfaceSet{}.serviceIngress(context.Background(), unreachableSource(t), "db", cfg)
	if !errors.Is(err, ErrBuildPlan) {
		t.Errorf("serviceIngress() = %v, want %v", err, ErrBuildPlan)
	}
}
