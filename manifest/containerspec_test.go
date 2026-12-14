package manifest

import (
	"errors"
	"testing"
)

func TestContainerValidate(t *testing.T) {
	c := ContainerSpec{}
	if err := c.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestContainerValidate_ValidNetwork(t *testing.T) {
	c := ContainerSpec{
		Network: Network{
			Ingress: []IngressRule{
				{Protocol: "tcp"},
			},
		},
	}
	if err := c.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestContainerValidate_InvalidNetwork(t *testing.T) {
	c := ContainerSpec{
		Network: Network{
			Ingress: []IngressRule{
				{Protocol: "nope"},
			},
		},
	}
	if err := c.Validate(); !errors.Is(err, ErrInvalidContainerSpec) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidContainerSpec)
	}
}
