package manifest

import (
	"errors"
	"testing"
)

func TestSchemaValidate(t *testing.T) {
	s := Schema{}
	if err := s.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestSchemaValidate_ValidWithDefault(t *testing.T) {
	s := Schema{
		Default: "foo",
		Params: []Param{
			{Name: "foo"},
		},
	}
	if err := s.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestSchemaValidate_InvalidParam(t *testing.T) {
	s := Schema{
		Params: []Param{
			{Name: ""},
		},
	}
	if err := s.Validate(); !errors.Is(err, ErrInvalidSchema) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidSchema)
	}
}

func TestSchemaValidate_DuplicateParam(t *testing.T) {
	s := Schema{
		Params: []Param{
			{Name: "foo"},
			{Name: "foo"},
		},
	}
	if err := s.Validate(); !errors.Is(err, ErrInvalidSchema) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidSchema)
	}
}

func TestSchemaValidate_DefaultInvalidName(t *testing.T) {
	s := Schema{Default: "Bad Name"}
	if err := s.Validate(); !errors.Is(err, ErrInvalidParamName) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidParamName)
	}
}

func TestSchemaValidate_DefaultNotInSchema(t *testing.T) {
	s := Schema{Default: "missing"}
	if err := s.Validate(); !errors.Is(err, ErrInvalidSchema) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidSchema)
	}
}
