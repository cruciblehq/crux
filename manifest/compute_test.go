package manifest

import (
	"errors"
	"testing"

	"github.com/cruciblehq/crux/utils/codec"
	"github.com/cruciblehq/crux/utils/crex"
)

func TestComputeValidate(t *testing.T) {
	c := Compute{
		Type: ComputeTypeLocal,
		Config: &ComputeLocal{
			Host: "h",
		},
	}
	if err := c.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestComputeValidate_ValidAWS(t *testing.T) {
	c := Compute{
		Type: ComputeTypeAWS,
		Config: &ComputeAWS{
			InstanceType: "t3.micro",
		},
	}
	if err := c.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestComputeValidate_NilConfig(t *testing.T) {
	c := Compute{Type: ComputeTypeLocal}
	if err := c.Validate(); !errors.Is(err, ErrInvalidCompute) || crex.Reason(err) != "the compute has no provider" {
		t.Errorf("Validate() = %v, want %v for the missing provider", err, ErrInvalidCompute)
	}
}

func TestComputeValidate_NotValidatable(t *testing.T) {
	c := Compute{
		Type:   ComputeTypeLocal,
		Config: "raw",
	}
	if err := c.Validate(); !errors.Is(err, ErrInvalidCompute) || crex.Reason(err) != "config type string is not validatable" {
		t.Errorf("Validate() = %v, want %v for the config type", err, ErrInvalidCompute)
	}
}

func TestComputeValidate_ConfigErrorPropagates(t *testing.T) {
	c := Compute{
		Type:   ComputeTypeLocal,
		Config: &ComputeLocal{},
	}
	if err := c.Validate(); !errors.Is(err, ErrInvalidCompute) || crex.Reason(err) != "the local compute has no host" {
		t.Errorf("Validate() = %v, want %v for the missing host", err, ErrInvalidCompute)
	}
}

func TestComputeEncode(t *testing.T) {
	c := &Compute{
		Type: ComputeTypeLocal,
		Config: &ComputeLocal{
			Host: "h",
		},
	}
	m, err := c.Encode(&codec.Codec{})
	if err != nil {
		t.Fatalf("Compute.Encode: %v", err)
	}
	out := m.(map[string]any)
	if out["type"] != ComputeTypeLocal {
		t.Fatalf("compute encode type = %v, want local", out["type"])
	}

	c = &Compute{Type: ComputeTypeAWS}
	m, err = c.Encode(&codec.Codec{})
	if err != nil {
		t.Fatalf("Compute.Encode(nil config): %v", err)
	}
	out = m.(map[string]any)
	if out["type"] != ComputeTypeAWS {
		t.Fatalf("compute encode type = %v, want aws", out["type"])
	}
}

func TestComputeDecodeRejectsNonMap(t *testing.T) {
	if err := (&Compute{}).Decode(&codec.Codec{}, "not a map"); !errors.Is(err, ErrInvalidCompute) {
		t.Fatalf("Compute.Decode(non-map) = %v, want %v", err, ErrInvalidCompute)
	}
}

func TestComputeDecodeUnknownType(t *testing.T) {
	err := (&Compute{}).Decode(codec.New("codec"), map[string]any{"type": "bogus"})
	if !errors.Is(err, ErrInvalidCompute) || crex.Reason(err) != `compute provider "bogus" is not one of aws or local` {
		t.Fatalf("Compute.Decode(unknown) = %v, want %v for the provider", err, ErrInvalidCompute)
	}
}
