package manifest

import (
	"errors"
	"testing"
)

func validPlan() Plan {
	return Plan{
		Version: PlanVersion,
		Resource: Resource{
			Type:    TypeBlueprint,
			Name:    "acme/shop",
			Version: "1.0.0",
		},
		Services: []Ref{
			{ID: "svc", Ref: "crucible/foo 1.0.0 sha256:abc"},
		},
		Infrastructure: Infrastructure{
			Compute: map[string]Compute{
				"c1": {Type: ComputeTypeLocal, Config: &ComputeLocal{Host: "h"}},
			},
			Networks: map[string]Network{
				"c1": {},
			},
		},
		Environments: map[string]Environment{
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

func TestPlanValidate_BadVersion(t *testing.T) {
	p := validPlan()
	p.Version = PlanVersion + 1
	if err := p.Validate(); !errors.Is(err, ErrInvalidPlan) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidPlan)
	}
}

func TestPlanValidate_InvalidResource(t *testing.T) {
	p := validPlan()
	p.Resource.Version = ""
	if err := p.Validate(); !errors.Is(err, ErrInvalidResource) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidResource)
	}
}

func TestPlanValidate_ResourceNotBlueprint(t *testing.T) {
	p := validPlan()
	p.Resource.Type = TypeService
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
	p.Gateway.Routes = []Route{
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
