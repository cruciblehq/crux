package manifest

import (
	"errors"
	"testing"
)

func TestEnvValidate(t *testing.T) {
	e := Env{
		ID: "prod",
		Vars: map[string]string{
			"DB_URL": "postgres://db",
		},
	}
	if err := e.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestEnvValidate_InvalidVarName(t *testing.T) {
	e := Env{
		ID: "prod",
		Vars: map[string]string{
			"DB-URL": "postgres://db",
		},
	}
	if err := e.Validate(); !errors.Is(err, ErrInvalidVarName) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidVarName)
	}
}

func TestEnvValidate_MissingID(t *testing.T) {
	e := Env{ID: ""}
	if err := e.Validate(); !errors.Is(err, ErrInvalidEnv) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidEnv)
	}
}

func TestEnvValidate_BadID(t *testing.T) {
	e := Env{ID: "Bad"}
	if err := e.Validate(); !errors.Is(err, ErrInvalidEnvID) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidEnvID)
	}
}
