package manifest

import (
	"errors"
	"testing"
)

func TestRecipeValidate(t *testing.T) {
	r := Recipe{Stages: []Stage{{From: "crucible/runtime 0.1.0"}}}
	if err := r.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestRecipeValidate_NoStages(t *testing.T) {
	r := Recipe{}
	if err := r.Validate(); !errors.Is(err, ErrInvalidRecipe) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidRecipe)
	}
}

func TestRecipeValidate_DuplicateStageNames(t *testing.T) {
	r := Recipe{Stages: []Stage{{Name: "build"}, {Name: "build"}}}
	if err := r.Validate(); !errors.Is(err, ErrDuplicateStageName) {
		t.Errorf("Validate() = %v, want %v", err, ErrDuplicateStageName)
	}
}

func TestRecipeValidate_InvalidStagePropagates(t *testing.T) {
	r := Recipe{Stages: []Stage{{Name: "bad name"}}}
	if err := r.Validate(); !errors.Is(err, ErrInvalidRecipe) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidRecipe)
	}
}

func TestRecipeOutputStage(t *testing.T) {
	if (&Recipe{}).OutputStage() != nil {
		t.Fatal("empty recipe should have nil output stage")
	}
	r := &Recipe{Stages: []Stage{{Name: "a"}, {Name: "b"}}}
	out := r.OutputStage()
	if out == nil || out.Name != "b" {
		t.Fatalf("OutputStage() = %+v, want stage b", out)
	}
}
