package workload

import (
	"errors"
	"testing"

	"github.com/cruciblehq/crux/spec/manifest"
	"github.com/cruciblehq/crux/utils/crex"
)

func validIdentity() Identity {
	return Identity{
		Blueprint: manifest.BlueprintID{Name: "acme/shop", Version: "1.0.0"},
		Service:   "api",
		Replica:   "api-1",
		Worker:    "main",
	}
}

func TestIdentityValidate(t *testing.T) {
	if err := validIdentity().Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestIdentityValidate_InvalidBlueprint(t *testing.T) {
	i := validIdentity()
	i.Blueprint.Version = "1.x"
	if err := i.Validate(); !errors.Is(err, ErrInvalidIdentity) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidIdentity)
	}
}

func TestIdentityValidate_NoWorker(t *testing.T) {
	i := validIdentity()
	i.Worker = ""
	err := i.Validate()
	if !errors.Is(err, ErrInvalidIdentity) || crex.Reason(err) != "the identity names no worker" {
		t.Errorf("Validate() = %v, want %v with the missing worker as reason", err, ErrInvalidIdentity)
	}
}
