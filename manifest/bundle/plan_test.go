package bundle

import (
	"errors"
	"testing"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest"
)

func validPlan() Plan {
	return Plan{
		Version: PlanVersion,
		Blueprint: manifest.Resource{
			Type:    manifest.TypeBlueprint,
			Name:    "acme/shop",
			Version: "1.0.0",
		},
		Services: []Service{
			{ID: "svc", Ref: "crucible/foo 1.0.0 sha256:abc"},
		},
		Infrastructure: Infrastructure{
			Compute: map[string]Compute{
				"c1": {Type: ComputeTypeLocal, Config: &ComputeLocal{Host: "h"}},
			},
		},
		Envs: map[string]manifest.Env{
			"prod": {ID: "prod"},
		},
		Slices: map[string]Slice{
			"s1": validSlice(),
		},
	}
}

func TestPlanValidate(t *testing.T) {
	p := validPlan()
	if err := p.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func planWithBinding() Plan {
	p := validPlan()
	p.Services[0].Bindings = map[string]Binding{
		"store": {Service: "db", Ports: []string{"sql"}},
	}
	p.Services = append(p.Services, Service{
		ID:  "db",
		Ref: "crucible/db 1.0.0 sha256:def",
		Ingress: manifest.Ingress{
			"sql": {Number: 5432, Protocol: manifest.ProtocolTCP},
		},
	})
	return p
}

func TestPlanValidate_Binding(t *testing.T) {
	p := planWithBinding()
	if err := p.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestPlanValidate_InvalidIngress(t *testing.T) {
	p := planWithBinding()
	p.Services[1].Ingress["sql"] = manifest.Port{Protocol: manifest.ProtocolTCP}
	err := p.Validate()
	if !errors.Is(err, ErrInvalidPlan) || !errors.Is(err, manifest.ErrInvalidIngress) {
		t.Errorf("Validate() = %v, want %v and %v", err, ErrInvalidPlan, manifest.ErrInvalidIngress)
	}
}

func TestPlanValidate_BindingToUnknownService(t *testing.T) {
	p := planWithBinding()
	p.Services[0].Bindings["store"] = Binding{Service: "cache"}
	if err := p.Validate(); !errors.Is(err, ErrInvalidPlan) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidPlan)
	}
}

func TestPlanValidate_BindingToUnknownIngress(t *testing.T) {
	p := planWithBinding()
	p.Services[0].Bindings["store"] = Binding{Service: "db", Ports: []string{"admin"}}
	err := p.Validate()
	if !errors.Is(err, ErrInvalidPlan) {
		t.Fatalf("Validate() = %v, want %v", err, ErrInvalidPlan)
	}
	if got, want := crex.Reason(err), `service "db" has no port "admin" (at service "svc" > dependency "store")`; got != want {
		t.Errorf("reason = %q, want %q", got, want)
	}
}

func TestPlanValidate_BadVersion(t *testing.T) {
	p := validPlan()
	p.Version = PlanVersion + 1
	if err := p.Validate(); !errors.Is(err, ErrInvalidPlan) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidPlan)
	}
}

func TestPlanValidate_InvalidBlueprint(t *testing.T) {
	p := validPlan()
	p.Blueprint.Version = ""
	if err := p.Validate(); !errors.Is(err, manifest.ErrInvalidResource) {
		t.Errorf("Validate() = %v, want %v", err, manifest.ErrInvalidResource)
	}
}

func TestPlanValidate_BlueprintNotBlueprint(t *testing.T) {
	p := validPlan()
	p.Blueprint.Type = manifest.TypeService
	if err := p.Validate(); !errors.Is(err, ErrInvalidPlan) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidPlan)
	}
}

func TestPlanValidate_LocalFileService(t *testing.T) {
	p := validPlan()
	p.Services[0].Ref = "file:///srv/foo.tar.zst sha256:abc"
	if err := p.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestPlanValidate_RouteToUnknownService(t *testing.T) {
	p := validPlan()
	p.Gateway.Routes = []manifest.Route{
		{Pattern: "/api", Service: "ghost"},
	}
	if err := p.Validate(); !errors.Is(err, ErrInvalidPlan) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidPlan)
	}
}

func TestPlanValidate_InvalidService(t *testing.T) {
	p := validPlan()
	p.Services[0].Ref = ""
	if err := p.Validate(); !errors.Is(err, ErrInvalidPlan) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidPlan)
	}
}

func TestPlanValidate_DuplicateServiceID(t *testing.T) {
	p := validPlan()
	p.Services = append(p.Services, p.Services[0])
	if err := p.Validate(); !errors.Is(err, ErrInvalidService) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidService)
	}
}

func TestPlanValidate_ServiceRefNotAService(t *testing.T) {
	p := validPlan()
	p.Services[0].Ref = "widget crucible/foo 1.0.0"
	if err := p.Validate(); !errors.Is(err, ErrInvalidPlan) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidPlan)
	}
}

func TestPlanValidate_ComputeError(t *testing.T) {
	p := validPlan()
	p.Infrastructure.Compute["c1"] = Compute{Type: ComputeTypeLocal}
	if err := p.Validate(); !errors.Is(err, ErrInvalidCompute) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidCompute)
	}
}

func TestPlanValidate_SliceError(t *testing.T) {
	p := validPlan()
	p.Slices["s1"] = Slice{Compute: "c1"}
	if err := p.Validate(); !errors.Is(err, ErrInvalidSlice) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidSlice)
	}
}

func TestPlanValidate_SliceOnUnknownCompute(t *testing.T) {
	p := validPlan()
	s := validSlice()
	s.Compute = "ghost"
	p.Slices["s1"] = s
	if err := p.Validate(); !errors.Is(err, ErrInvalidPlan) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidPlan)
	}
}

func TestPlanBlueprintID(t *testing.T) {
	p := validPlan()
	if got := p.BlueprintID(); got != (BlueprintID{
		Name:    "acme/shop",
		Version: "1.0.0",
	}) {
		t.Fatalf("Plan.BlueprintID() = %v, want acme.shop.1.0.0", got)
	}
}
