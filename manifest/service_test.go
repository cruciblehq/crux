package manifest

import (
	"errors"
	"testing"

	"github.com/cruciblehq/crux/codec"
)

func TestServiceValidate(t *testing.T) {
	s := Service{
		Stages: Recipe{
			{From: "img"},
		},
		Entrypoint: []string{"/bin/app"},
	}
	if err := s.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestServiceValidate_MissingEntrypoint(t *testing.T) {
	s := Service{
		Stages: Recipe{
			{From: "img"},
		},
	}
	if err := s.Validate(); !errors.Is(err, ErrInvalidService) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidService)
	}
}

func TestServiceValidate_InvalidSchema(t *testing.T) {
	s := Service{
		Stages: Recipe{
			{From: "img"},
		},
		Entrypoint: []string{"/bin/app"},
		Schema: &Schema{
			Params: []Param{
				{Name: ""},
			},
		},
	}
	if err := s.Validate(); !errors.Is(err, ErrInvalidSchema) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidSchema)
	}
}

func TestServiceValidate_InvalidRecipe(t *testing.T) {
	s := Service{
		Entrypoint: []string{"/bin/app"},
	}
	if err := s.Validate(); !errors.Is(err, ErrInvalidRecipe) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidRecipe)
	}
}

func TestServiceValidate_InvalidRequiresRef(t *testing.T) {
	s := Service{
		Stages: Recipe{
			{From: "img"},
		},
		Entrypoint: []string{"/bin/app"},
		Requires: map[string]Requirement{
			"db": {Ref: "::bad::", Description: "Stores orders."},
		},
	}
	if err := s.Validate(); !errors.Is(err, ErrInvalidService) || !errors.Is(err, ErrInvalidRequirement) {
		t.Errorf("Validate() = %v, want %v and %v", err, ErrInvalidService, ErrInvalidRequirement)
	}
}

func TestServiceValidate_InvalidDependencyName(t *testing.T) {
	s := Service{
		Stages: Recipe{
			{From: "img"},
		},
		Entrypoint: []string{"/bin/app"},
		Requires: map[string]Requirement{
			"Db": {Ref: "ns/db 1.0.0", Description: "Stores orders."},
		},
	}
	if err := s.Validate(); !errors.Is(err, ErrInvalidService) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidService)
	}
}

func TestServiceValidate_InvalidIngress(t *testing.T) {
	s := Service{
		Stages: Recipe{
			{From: "img"},
		},
		Entrypoint: []string{"/bin/app"},
		Ingress: Ingress{
			"http": {Number: 8080, Protocol: "sctp"},
		},
	}
	if err := s.Validate(); !errors.Is(err, ErrInvalidService) || !errors.Is(err, ErrInvalidIngress) {
		t.Errorf("Validate() = %v, want %v and %v", err, ErrInvalidService, ErrInvalidIngress)
	}
}

func TestServiceEncodeIngressAndRequires(t *testing.T) {
	s := Service{
		Stages: Recipe{
			{From: "img"},
		},
		Entrypoint: []string{"/bin/app"},
		Ingress: Ingress{
			"http": {Number: 8080, Protocol: ProtocolTCP},
		},
		Requires: map[string]Requirement{
			"db": {Ref: "ns/db 1.0.0", Description: "Stores orders."},
		},
	}
	m, err := s.Encode(codec.New("codec"))
	if err != nil {
		t.Fatalf("Encode() = %v", err)
	}
	encoded := m.(map[string]any)
	http := encoded["ingress"].(map[string]any)["http"].(map[string]any)
	if http["port"] != uint16(8080) || http["protocol"] != ProtocolTCP {
		t.Errorf("ingress http = %v, want port 8080 over tcp", http)
	}
	db := encoded["requires"].(map[string]any)["db"].(map[string]any)
	if db["ref"] != "ns/db 1.0.0" || db["description"] != "Stores orders." {
		t.Errorf("requires db = %v, want its ref and description", db)
	}
}
