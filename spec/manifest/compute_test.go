package manifest

import (
	"errors"
	"testing"

	"github.com/cruciblehq/utils-go/codec"
)

func TestComputeValidate(t *testing.T) {
	c := Compute{Type: ComputeTypeLocal, Config: &ComputeLocal{Host: "h"}}
	if err := c.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestComputeValidate_ValidAWS(t *testing.T) {
	c := Compute{Type: ComputeTypeAWS, Config: &ComputeAWS{InstanceType: "t3.micro"}}
	if err := c.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestComputeValidate_NilConfig(t *testing.T) {
	c := Compute{Type: ComputeTypeLocal}
	if err := c.Validate(); !errors.Is(err, ErrMissingComputeProvider) {
		t.Errorf("Validate() = %v, want %v", err, ErrMissingComputeProvider)
	}
}

func TestComputeValidate_NotValidatable(t *testing.T) {
	c := Compute{Type: ComputeTypeLocal, Config: "raw"}
	if err := c.Validate(); !errors.Is(err, ErrInvalidComputeType) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidComputeType)
	}
}

func TestComputeValidate_ConfigErrorPropagates(t *testing.T) {
	c := Compute{Type: ComputeTypeLocal, Config: &ComputeLocal{}}
	if err := c.Validate(); !errors.Is(err, ErrMissingComputeHost) {
		t.Errorf("Validate() = %v, want %v", err, ErrMissingComputeHost)
	}
}

func TestComputeEncode(t *testing.T) {
	c := &Compute{Type: ComputeTypeLocal, Config: &ComputeLocal{Host: "h"}}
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
	if err := (&Compute{}).Decode(&codec.Codec{}, "not a map"); !errors.Is(err, ErrDecodeFailed) {
		t.Fatalf("Compute.Decode(non-map) = %v, want ErrDecodeFailed", err)
	}
}

func TestComputeDecodeUnknownType(t *testing.T) {
	err := (&Compute{}).Decode(&codec.Codec{}, map[string]any{"type": "bogus"})
	if !errors.Is(err, ErrInvalidComputeType) {
		t.Fatalf("Compute.Decode(unknown) = %v, want ErrInvalidComputeType", err)
	}
}
