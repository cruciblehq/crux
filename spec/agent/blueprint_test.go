package agent

import (
	"errors"
	"testing"

	"github.com/cruciblehq/crux/spec/manifest"
	"github.com/cruciblehq/crux/spec/reference"
)

func validBlueprintInfo() BlueprintInfo {
	return BlueprintInfo{
		Compute: "c1",
		Services: []manifest.Ref{
			{ID: "api", Ref: "acme/api 1.0.0 sha256:abc"},
		},
		Environments: map[string]manifest.Environment{
			"prod": {ID: "prod"},
		},
		Slices: map[string]manifest.Slice{"s1": {
			Compute: "c1",
			Replicas: []manifest.Replica{
				{ID: "api-7f3k", Service: "api", Environment: "prod", Workers: []manifest.Worker{{Name: "main"}}},
			},
		}},
	}
}

func TestBlueprintInfoFor(t *testing.T) {
	p := &manifest.Plan{
		Resource: manifest.Resource{
			Type:    manifest.TypeBlueprint,
			Name:    "acme/shop",
			Version: "2.0.0",
		},
		Services: []manifest.Ref{
			{ID: "api", Ref: "acme/api 1.0.0 sha256:abc"},
			{ID: "web", Ref: "acme/web 1.0.0 sha256:def"},
		},
		Environments: map[string]manifest.Environment{
			"prod":  {ID: "prod"},
			"stage": {ID: "stage"},
		},
		Slices: map[string]manifest.Slice{
			"s1": {Compute: "c1", Replicas: []manifest.Replica{{ID: "api-7f3k", Service: "api", Environment: "prod", Workers: []manifest.Worker{{Name: "main"}}}}},
			"s2": {Compute: "c2", Replicas: []manifest.Replica{{ID: "web-9a2b", Service: "web", Environment: "stage", Workers: []manifest.Worker{{Name: "main"}}}}},
		},
	}

	id, info := BlueprintInfoFor(p, "c1")
	if id != (manifest.BlueprintID{
		Name:    "acme/shop",
		Version: "2.0.0",
	}) {
		t.Errorf("BlueprintInfoFor() id = %v, want acme/shop 2.0.0", id)
	}
	if info.Compute != "c1" {
		t.Errorf("BlueprintInfoFor() Compute = %q, want %q", info.Compute, "c1")
	}
	if len(info.Slices) != 1 || len(info.Services) != 1 || len(info.Environments) != 1 {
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
	if err := b.Validate(); !errors.Is(err, ErrInvalidBlueprintInfo) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidBlueprintInfo)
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
	if err := b.Validate(); !errors.Is(err, manifest.ErrInvalidReplica) {
		t.Errorf("Validate() = %v, want %v", err, manifest.ErrInvalidReplica)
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
