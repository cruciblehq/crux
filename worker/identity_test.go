package worker

import (
	"errors"
	"slices"
	"testing"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest/bundle"
)

func validIdentity() Identity {
	return Identity{
		Blueprint: bundle.BlueprintID{Name: "acme/shop", Version: "1.0.0"},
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

func TestIdentityLogAttrs(t *testing.T) {
	want := []any{"blueprint", "acme.shop.1.0.0", "service", "api", "replica", "api-1", "worker", "main"}
	if got := validIdentity().LogAttrs(); !slices.Equal(got, want) {
		t.Errorf("LogAttrs() = %v, want %v", got, want)
	}
}
