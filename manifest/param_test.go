package manifest

import (
	"errors"
	"testing"
)

func TestParamValidate(t *testing.T) {
	p := Param{Name: "count"}
	if err := p.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestParamEnvName(t *testing.T) {
	p := Param{Name: "db_url"}
	if got := p.EnvName(); got != "DB_URL" {
		t.Errorf("EnvName() = %q, want %q", got, "DB_URL")
	}
}

func TestParamValidate_StringDefault(t *testing.T) {
	p := Param{
		Name:    "shell",
		Default: "/bin/sh",
	}
	if err := p.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestParamValidate_IntDefault(t *testing.T) {
	p := Param{
		Name:    "n",
		Default: 3,
	}
	if err := p.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestParamValidate_BoolDefault(t *testing.T) {
	p := Param{
		Name:    "flag",
		Default: true,
	}
	if err := p.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestParamValidate_MissingName(t *testing.T) {
	p := Param{Name: ""}
	if err := p.Validate(); !errors.Is(err, ErrInvalidParam) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidParam)
	}
}

func TestParamValidate_BadName(t *testing.T) {
	p := Param{Name: "Bad"}
	if err := p.Validate(); !errors.Is(err, ErrInvalidParamName) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidParamName)
	}
}

func TestParamValidate_BadDefaultType(t *testing.T) {
	p := Param{
		Name:    "x",
		Default: []string{"a"},
	}
	if err := p.Validate(); !errors.Is(err, ErrInvalidParam) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidParam)
	}
}
