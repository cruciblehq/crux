package agent

import (
	"errors"
	"testing"

	"github.com/cruciblehq/crux/manifest"
	"github.com/cruciblehq/crux/manifest/bundle"
	"github.com/cruciblehq/crux/reference"
)

func validBlueprintInfo() BlueprintInfo {
	return BlueprintInfo{
		Compute: "c1",
		Services: []bundle.Service{
			{ID: "api", Ref: "acme/api 1.0.0 sha256:abc"},
		},
		Envs: map[string]manifest.Env{
			"prod": {ID: "prod"},
		},
		Slices: map[string]bundle.Slice{"s1": {
			Compute: "c1",
			Replicas: []bundle.Replica{
				{ID: "api-7f3k", Service: "api", Env: "prod", Workers: []bundle.Worker{{Name: "main"}}},
			},
		}},
	}
}

func TestBlueprintInfoFor(t *testing.T) {
	p := &bundle.Plan{
		Blueprint: manifest.Resource{
			Type:    manifest.TypeBlueprint,
			Name:    "acme/shop",
			Version: "2.0.0",
		},
		Services: []bundle.Service{
			{ID: "api", Ref: "acme/api 1.0.0 sha256:abc"},
			{ID: "web", Ref: "acme/web 1.0.0 sha256:def"},
		},
		Infrastructure: bundle.Infrastructure{
			Compute: map[string]bundle.Compute{
				"c1": {Type: bundle.ComputeTypeLocal, Config: &bundle.ComputeLocal{Host: "h1"}},
				"c2": {Type: bundle.ComputeTypeLocal, Config: &bundle.ComputeLocal{Host: "h2"}},
			},
		},
		Envs: map[string]manifest.Env{
			"prod":  {ID: "prod"},
			"stage": {ID: "stage"},
		},
		Slices: map[string]bundle.Slice{
			"s1": {Compute: "c1", Replicas: []bundle.Replica{{ID: "api-7f3k", Service: "api", Env: "prod", Workers: []bundle.Worker{{Name: "main"}}}}},
			"s2": {Compute: "c2", Replicas: []bundle.Replica{{ID: "web-9a2b", Service: "web", Env: "stage", Workers: []bundle.Worker{{Name: "main"}}}}},
		},
	}

	id, info, err := BlueprintInfoFor(p, "c1")
	if err != nil {
		t.Fatalf("BlueprintInfoFor() = %v, want nil", err)
	}
	if id != (bundle.BlueprintID{
		Name:    "acme/shop",
		Version: "2.0.0",
	}) {
		t.Errorf("BlueprintInfoFor() id = %v, want acme/shop 2.0.0", id)
	}
	if info.Compute != "c1" {
		t.Errorf("BlueprintInfoFor() Compute = %q, want %q", info.Compute, "c1")
	}
	if len(info.Slices) != 1 || len(info.Services) != 1 || len(info.Envs) != 1 {
		t.Fatalf("BlueprintInfoFor() = %+v, want only s1, api and prod", info)
	}
	if info.Services[0].ID != "api" {
		t.Errorf("BlueprintInfoFor() Services = %v, want api", info.Services)
	}
	if err := info.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestBlueprintInfoValidate(t *testing.T) {
	b := validBlueprintInfo()
	if err := b.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestBlueprintInfoValidate_NoCompute(t *testing.T) {
	b := validBlueprintInfo()
	b.Compute = ""
	if err := b.Validate(); !errors.Is(err, ErrInvalidBlueprintInfo) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidBlueprintInfo)
	}
}

func TestBlueprintInfoValidate_SliceOnAnotherCompute(t *testing.T) {
	b := validBlueprintInfo()
	b.Compute = "c2"
	if err := b.Validate(); !errors.Is(err, ErrInvalidBlueprintInfo) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidBlueprintInfo)
	}
}

func TestBlueprintInfoValidate_LocalService(t *testing.T) {
	b := validBlueprintInfo()
	b.Services[0].Ref = "file:///srv/api.tar.zst sha256:abc"
	if err := b.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestBlueprintInfoValidate_ServiceNotFrozen(t *testing.T) {
	b := validBlueprintInfo()
	b.Services[0].Ref = "file:///srv/api.tar.zst"
	err := b.Validate()
	if !errors.Is(err, ErrInvalidBlueprintInfo) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidBlueprintInfo)
	}
	if !errors.Is(err, bundle.ErrInvalidService) {
		t.Errorf("Validate() = %v, want %v", err, bundle.ErrInvalidService)
	}
}

func TestBlueprintInfoValidate_InvalidService(t *testing.T) {
	b := validBlueprintInfo()
	b.Services[0].Ref = "Acme/api 1.0.0 sha256:abc"
	if err := b.Validate(); !errors.Is(err, reference.ErrInvalidNamespace) {
		t.Errorf("Validate() = %v, want %v", err, reference.ErrInvalidNamespace)
	}
}

func TestBlueprintInfoValidate_ReplicaOfMissingService(t *testing.T) {
	b := validBlueprintInfo()
	b.Services = nil
	if err := b.Validate(); !errors.Is(err, bundle.ErrInvalidReplica) {
		t.Errorf("Validate() = %v, want %v", err, bundle.ErrInvalidReplica)
	}
}

func TestBlueprintInfoValidate_BindingToUnservedPort(t *testing.T) {
	b := validBlueprintInfo()
	b.Services = append(b.Services, bundle.Service{ID: "db", Ref: "acme/db 1.0.0 sha256:def"})
	b.Services[0].Bindings = map[string]bundle.Binding{"db": {Service: "db", Ports: []string{"sql"}}}
	err := b.Validate()
	if !errors.Is(err, ErrInvalidBlueprintInfo) || !errors.Is(err, bundle.ErrInvalidBinding) {
		t.Errorf("Validate() = %v, want %v and %v", err, ErrInvalidBlueprintInfo, bundle.ErrInvalidBinding)
	}
}

func TestBlueprintInfoValidate_BindingToServiceOnOtherCompute(t *testing.T) {
	b := validBlueprintInfo()
	b.Services[0].Bindings = map[string]bundle.Binding{"db": {Service: "db", Ports: []string{"sql"}}}
	if err := b.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestBlueprintInfoValidate_TokenWithRegistry(t *testing.T) {
	b := validBlueprintInfo()
	b.Token, b.TokenRegistry = "token", "https://hub.example.com"
	if err := b.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestBlueprintInfoValidate_TokenWithoutRegistry(t *testing.T) {
	b := validBlueprintInfo()
	b.Token = "token"
	if err := b.Validate(); !errors.Is(err, ErrInvalidBlueprintInfo) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidBlueprintInfo)
	}
}

func TestBlueprintInfoValidate_RegistryWithoutToken(t *testing.T) {
	b := validBlueprintInfo()
	b.TokenRegistry = "https://hub.example.com"
	if err := b.Validate(); !errors.Is(err, ErrInvalidBlueprintInfo) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidBlueprintInfo)
	}
}

func TestBlueprintInfoValidate_InvalidTokenRegistry(t *testing.T) {
	b := validBlueprintInfo()
	b.Token, b.TokenRegistry = "token", "hub.example.com"
	if err := b.Validate(); !errors.Is(err, reference.ErrInvalidRegistry) {
		t.Errorf("Validate() = %v, want %v", err, reference.ErrInvalidRegistry)
	}
}

func TestBlueprintInfoIssuer_NoToken(t *testing.T) {
	b := validBlueprintInfo()
	reg, err := b.Issuer()
	if err != nil {
		t.Fatalf("Issuer() = %v, want nil", err)
	}
	if reg != (reference.Registry{}) {
		t.Errorf("Issuer() = %v, want the zero registry", reg)
	}
}

func TestBlueprintInfoIssuer_Token(t *testing.T) {
	b := validBlueprintInfo()
	b.Token, b.TokenRegistry = "token", "https://hub.example.com"
	reg, err := b.Issuer()
	if err != nil {
		t.Fatalf("Issuer() = %v, want nil", err)
	}
	if reg == (reference.Registry{}) {
		t.Errorf("Issuer() = the zero registry, want hub.example.com")
	}
}

func validBlueprint() Blueprint {
	return Blueprint{
		ID: bundle.BlueprintID{
			Name:    "acme/shop",
			Version: "1.0.0",
		},
		Running: true,
		Replicas: []ReplicaState{
			{ID: "api-7f3k", Service: "api", Slice: "s1", Workers: []WorkerState{{Name: "main", Image: "sha256:aaa", Running: true}}},
		},
	}
}

func TestBlueprintValidate(t *testing.T) {
	if err := validBlueprint().Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestBlueprintValidateBadID(t *testing.T) {
	b := validBlueprint()
	b.ID.Version = "1.x"
	err := b.Validate()
	if !errors.Is(err, ErrInvalidBlueprint) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidBlueprint)
	}
	if !errors.Is(err, bundle.ErrInvalidBlueprintID) {
		t.Errorf("Validate() = %v, want %v", err, bundle.ErrInvalidBlueprintID)
	}
}

func TestBlueprintValidateBadReplica(t *testing.T) {
	b := validBlueprint()
	b.Replicas[0].Service = ""
	err := b.Validate()
	if !errors.Is(err, ErrInvalidBlueprint) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidBlueprint)
	}
	if !errors.Is(err, ErrInvalidReplicaState) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidReplicaState)
	}
}

func TestBlueprintListValidate(t *testing.T) {
	l := BlueprintList{
		Blueprints: []bundle.BlueprintID{validBlueprint().ID},
	}
	if err := l.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestBlueprintListValidateBadID(t *testing.T) {
	l := BlueprintList{
		Blueprints: []bundle.BlueprintID{{Name: "shop", Version: "1.0.0"}},
	}
	if err := l.Validate(); !errors.Is(err, ErrInvalidBlueprintList) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidBlueprintList)
	}
}

func TestReplicaStateValidateNoID(t *testing.T) {
	r := validBlueprint().Replicas[0]
	r.ID = ""
	if err := r.Validate(); !errors.Is(err, ErrInvalidReplicaState) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidReplicaState)
	}
}

func TestReplicaStateValidateNoSlice(t *testing.T) {
	r := validBlueprint().Replicas[0]
	r.Slice = ""
	if err := r.Validate(); !errors.Is(err, ErrInvalidReplicaState) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidReplicaState)
	}
}

func TestReplicaStateValidateBadWorker(t *testing.T) {
	r := validBlueprint().Replicas[0]
	r.Workers[0].Image = ""
	err := r.Validate()
	if !errors.Is(err, ErrInvalidReplicaState) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidReplicaState)
	}
	if !errors.Is(err, ErrInvalidWorkerState) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidWorkerState)
	}
}

func TestWorkerStateValidateNoName(t *testing.T) {
	w := WorkerState{Image: "sha256:aaa"}
	if err := w.Validate(); !errors.Is(err, ErrInvalidWorkerState) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidWorkerState)
	}
}

func TestWorkerStateValidateNegativeRestarts(t *testing.T) {
	w := WorkerState{
		Name:     "main",
		Image:    "sha256:aaa",
		Restarts: -1,
	}
	if err := w.Validate(); !errors.Is(err, ErrInvalidWorkerState) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidWorkerState)
	}
}
