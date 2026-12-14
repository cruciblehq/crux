package manifest

import (
	"errors"
	"testing"

	"github.com/cruciblehq/crux/utils/crex"
)

func TestInfrastructureValidate(t *testing.T) {
	i := Infrastructure{
		Compute: map[string]Compute{
			"c": {Type: ComputeTypeLocal, Config: &ComputeLocal{Host: "h"}},
		},
		Networks: map[string]Network{
			"n": {},
		},
	}
	if err := i.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestInfrastructureValidate_Empty(t *testing.T) {
	i := Infrastructure{}
	if err := i.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestInfrastructureValidate_BadCompute(t *testing.T) {
	i := Infrastructure{
		Compute: map[string]Compute{
			"c": {Type: ComputeTypeLocal},
		},
	}
	if err := i.Validate(); !errors.Is(err, ErrInvalidInfrastructure) || crex.Reason(err) != `the compute has no provider (at compute "c")` {
		t.Errorf("Validate() = %v, want %v for the compute without a provider", err, ErrInvalidInfrastructure)
	}
}

func TestInfrastructureValidate_BadNetwork(t *testing.T) {
	i := Infrastructure{
		Networks: map[string]Network{
			"n": {Ingress: []IngressRule{{Protocol: "nope"}}},
		},
	}
	if err := i.Validate(); !errors.Is(err, ErrInvalidNetwork) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidNetwork)
	}
}
