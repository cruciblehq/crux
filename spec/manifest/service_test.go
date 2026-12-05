package manifest

import (
	"errors"
	"testing"
)

func TestServiceValidate(t *testing.T) {
	s := Service{
		Recipe: Recipe{
			Stages: []Stage{
				{From: "img"},
			},
		},
		Entrypoint: []string{"/bin/app"},
	}
	if err := s.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestServiceValidate_MissingEntrypoint(t *testing.T) {
	s := Service{
		Recipe: Recipe{
			Stages: []Stage{
				{From: "img"},
			},
		},
	}
	if err := s.Validate(); !errors.Is(err, ErrInvalidService) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidService)
	}
}

func TestServiceValidate_InvalidSchema(t *testing.T) {
	s := Service{
		Recipe: Recipe{
			Stages: []Stage{
				{From: "img"},
			},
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
		Recipe: Recipe{
			Stages: []Stage{
				{From: "img"},
			},
		},
		Entrypoint: []string{"/bin/app"},
		Requires:   []string{"::bad::"},
	}
	if err := s.Validate(); !errors.Is(err, ErrInvalidService) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidService)
	}
}
