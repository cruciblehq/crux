package companion

import (
	"errors"
	"slices"
	"testing"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest/bundle"
)

func validIdentity() WorkerIdentity {
	return WorkerIdentity{
		Blueprint: bundle.BlueprintID{Name: "acme/shop", Version: "1.0.0"},
		Service:   "api",
		Replica:   "api-1",
		Worker:    "main",
	}
}

func TestWorkerIdentityValidate(t *testing.T) {
	if err := validIdentity().Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestWorkerIdentityValidate_InvalidBlueprint(t *testing.T) {
	i := validIdentity()
	i.Blueprint.Version = "1.x"
	if err := i.Validate(); !errors.Is(err, ErrInvalidWorkerIdentity) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidWorkerIdentity)
	}
}

func TestWorkerIdentityValidate_NoWorker(t *testing.T) {
	i := validIdentity()
	i.Worker = ""
	err := i.Validate()
	if !errors.Is(err, ErrInvalidWorkerIdentity) || crex.Reason(err) != "the identity names no worker" {
		t.Errorf("Validate() = %v, want %v with the missing worker as reason", err, ErrInvalidWorkerIdentity)
	}
}

func TestWorkerIdentityLogAttrs(t *testing.T) {
	want := []any{"blueprint", "acme.shop.1.0.0", "service", "api", "replica", "api-1", "worker", "main"}
	if got := validIdentity().LogAttrs(); !slices.Equal(got, want) {
		t.Errorf("LogAttrs() = %v, want %v", got, want)
	}
}
