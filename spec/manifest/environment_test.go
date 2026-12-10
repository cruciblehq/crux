package manifest

import (
	"errors"
	"testing"
)

func TestEnvironmentValidate(t *testing.T) {
	e := Environment{
		ID: "prod",
		Variables: map[string]string{
			"DB_URL": "postgres://db",
		},
	}
	if err := e.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestEnvironmentValidate_InvalidVariableName(t *testing.T) {
	e := Environment{
		ID: "prod",
		Variables: map[string]string{
			"DB-URL": "postgres://db",
		},
	}
	if err := e.Validate(); !errors.Is(err, ErrInvalidEnvironmentVariable) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidEnvironmentVariable)
	}
}

func TestEnvironmentValidate_MissingID(t *testing.T) {
	e := Environment{ID: ""}
	if err := e.Validate(); !errors.Is(err, ErrInvalidEnvironment) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidEnvironment)
	}
}

func TestEnvironmentValidate_BadID(t *testing.T) {
	e := Environment{ID: "Bad"}
	if err := e.Validate(); !errors.Is(err, ErrInvalidEnvironmentID) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidEnvironmentID)
	}
}
