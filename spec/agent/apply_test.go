package agent

import (
	"errors"
	"testing"

	"github.com/cruciblehq/spec/manifest"
	"github.com/cruciblehq/spec/reference"
)

func validApplyRequest() ApplyRequest {
	return ApplyRequest{
		Blueprint:    manifest.BlueprintID{Name: "acme/shop", Version: "1.0.0"},
		Compute:      "c1",
		Services:     []manifest.Ref{{ID: "api", Ref: "acme/api 1.0.0 sha256:abc"}},
		Environments: map[string]manifest.Environment{"prod": {ID: "prod"}},
		Slices: map[string]manifest.Slice{"s1": {
			Compute:  "c1",
			Replicas: []manifest.Replica{{ID: "api-7f3k", Service: "api", Environment: "prod", Workers: []manifest.Worker{{Name: "main"}}}},
		}},
	}
}

func TestApplyRequestFor(t *testing.T) {
	p := &manifest.Plan{
		Resource: manifest.Resource{Type: manifest.TypeBlueprint, Name: "acme/shop", Version: "2.0.0"},
		Services: []manifest.Ref{{ID: "api", Ref: "acme/api 1.0.0 sha256:abc"}, {ID: "web", Ref: "acme/web 1.0.0 sha256:def"}},
		Environments: map[string]manifest.Environment{
			"prod":  {ID: "prod"},
			"stage": {ID: "stage"},
		},
		Slices: map[string]manifest.Slice{
			"s1": {Compute: "c1", Replicas: []manifest.Replica{{ID: "api-7f3k", Service: "api", Environment: "prod", Workers: []manifest.Worker{{Name: "main"}}}}},
			"s2": {Compute: "c2", Replicas: []manifest.Replica{{ID: "web-9a2b", Service: "web", Environment: "stage", Workers: []manifest.Worker{{Name: "main"}}}}},
		},
	}

	req := ApplyRequestFor(p, "c1")
	if req.Blueprint != (manifest.BlueprintID{Name: "acme/shop", Version: "2.0.0"}) || req.Compute != "c1" {
		t.Errorf("ApplyRequestFor() = blueprint %q on %q, want acme.shop.2.0.0 on c1", req.Blueprint, req.Compute)
	}
	if len(req.Slices) != 1 || len(req.Services) != 1 || len(req.Environments) != 1 {
		t.Fatalf("ApplyRequestFor() = %+v, want only s1, api and prod", req)
	}
	if req.Services[0].ID != "api" {
		t.Errorf("ApplyRequestFor().Services = %v, want api", req.Services)
	}
	if err := req.Validate(); err != nil {
		t.Errorf("ApplyRequestFor().Validate() = %v, want nil", err)
	}
}

func TestApplyRequestValidate(t *testing.T) {
	r := validApplyRequest()
	if err := r.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestApplyRequestValidate_InvalidBlueprint(t *testing.T) {
	r := validApplyRequest()
	r.Blueprint.Version = "1"
	if err := r.Validate(); !errors.Is(err, manifest.ErrInvalidBlueprintID) {
		t.Errorf("Validate() = %v, want %v", err, manifest.ErrInvalidBlueprintID)
	}
}

func TestApplyRequestValidate_NoCompute(t *testing.T) {
	r := validApplyRequest()
	r.Compute = ""
	if err := r.Validate(); !errors.Is(err, ErrInvalidApply) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidApply)
	}
}

func TestApplyRequestValidate_SliceOnAnotherCompute(t *testing.T) {
	r := validApplyRequest()
	r.Compute = "c2"
	if err := r.Validate(); !errors.Is(err, ErrInvalidApply) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidApply)
	}
}

func TestApplyRequestValidate_LocalService(t *testing.T) {
	r := validApplyRequest()
	r.Services[0].Ref = "file:///srv/api.tar.zst sha256:abc"
	if err := r.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestApplyRequestValidate_ServiceNotFrozen(t *testing.T) {
	r := validApplyRequest()
	r.Services[0].Ref = "file:///srv/api.tar.zst"
	if err := r.Validate(); !errors.Is(err, ErrInvalidApply) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidApply)
	}
}

func TestApplyRequestValidate_InvalidService(t *testing.T) {
	r := validApplyRequest()
	r.Services[0].Ref = "Acme/api 1.0.0 sha256:abc"
	if err := r.Validate(); !errors.Is(err, reference.ErrInvalidNamespace) {
		t.Errorf("Validate() = %v, want %v", err, reference.ErrInvalidNamespace)
	}
}

func TestApplyRequestValidate_ReplicaOfMissingService(t *testing.T) {
	r := validApplyRequest()
	r.Services = nil
	if err := r.Validate(); !errors.Is(err, manifest.ErrInvalidReplica) {
		t.Errorf("Validate() = %v, want %v", err, manifest.ErrInvalidReplica)
	}
}

func TestApplyRequestValidate_TokenWithRegistry(t *testing.T) {
	r := validApplyRequest()
	r.Token, r.TokenRegistry = "token", "https://hub.example.com"
	if err := r.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestApplyRequestValidate_TokenWithoutRegistry(t *testing.T) {
	r := validApplyRequest()
	r.Token = "token"
	if err := r.Validate(); !errors.Is(err, ErrInvalidApply) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidApply)
	}
}

func TestApplyRequestValidate_RegistryWithoutToken(t *testing.T) {
	r := validApplyRequest()
	r.TokenRegistry = "https://hub.example.com"
	if err := r.Validate(); !errors.Is(err, ErrInvalidApply) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidApply)
	}
}

func TestApplyRequestValidate_InvalidTokenRegistry(t *testing.T) {
	r := validApplyRequest()
	r.Token, r.TokenRegistry = "token", "hub.example.com"
	if err := r.Validate(); !errors.Is(err, reference.ErrInvalidRegistry) {
		t.Errorf("Validate() = %v, want %v", err, reference.ErrInvalidRegistry)
	}
}
