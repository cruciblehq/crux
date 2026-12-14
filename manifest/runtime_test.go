package manifest

import (
	"errors"
	"testing"

	"github.com/cruciblehq/crux/utils/codec"
)

func TestRuntimeValidate(t *testing.T) {
	rt := Runtime{
		Recipe: Recipe{
			Stages: []Stage{
				{From: "img"},
			},
		},
	}
	if err := rt.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestRuntimeValidate_ValidWithSchema(t *testing.T) {
	rt := Runtime{
		Recipe: Recipe{
			Stages: []Stage{
				{From: "img"},
			},
		},
		Schema: &Schema{
			Params: []Param{
				{Name: "ok"},
			},
		},
	}
	if err := rt.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestRuntimeValidate_InvalidSchema(t *testing.T) {
	rt := Runtime{
		Recipe: Recipe{
			Stages: []Stage{
				{From: "img"},
			},
		},
		Schema: &Schema{
			Params: []Param{
				{Name: ""},
			},
		},
	}
	if err := rt.Validate(); !errors.Is(err, ErrInvalidRuntime) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidRuntime)
	}
}

func TestRuntimeValidate_EmptyRecipe(t *testing.T) {
	rt := Runtime{}
	if err := rt.Validate(); !errors.Is(err, ErrInvalidRecipe) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidRecipe)
	}
}

func TestRuntimeEncode(t *testing.T) {
	rt := &Runtime{
		Recipe: Recipe{
			Stages: []Stage{
				{From: "img"},
			},
		},
		Schema: &Schema{
			Params: []Param{
				{Name: "p"},
			},
		},
	}
	m, err := rt.Encode(&codec.Codec{})
	if err != nil {
		t.Fatalf("Runtime.Encode: %v", err)
	}
	out := m.(map[string]any)
	if _, ok := out["stages"]; !ok {
		t.Fatalf("runtime encode missing stages: %v", out)
	}
	if _, ok := out["schema"]; !ok {
		t.Fatalf("runtime encode missing schema: %v", out)
	}
}
