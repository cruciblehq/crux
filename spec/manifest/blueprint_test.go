package manifest

import (
	"errors"
	"fmt"
	"testing"

	"github.com/cruciblehq/crux/utils/crex"
)

func TestBlueprintValidate_DuplicateServiceReason(t *testing.T) {
	b := &Blueprint{
		Services: []Ref{
			{ID: "api", Ref: "acme/api 1.0.0"},
			{ID: "api", Ref: "acme/web 1.0.0"},
		},
	}
	const want = `service ID "api" appears more than once`
	if got := crex.Reason(b.Validate()); got != want {
		t.Errorf("Reason() = %q, want %q", got, want)
	}
}

func TestBlueprintValidatePortable(t *testing.T) {
	b := &Blueprint{
		Services: []Ref{
			{ID: "api", Ref: "acme/api 1.0.0"},
		},
	}
	if err := b.ValidatePortable(); err != nil {
		t.Errorf("ValidatePortable() = %v, want nil", err)
	}
}

func TestBlueprintValidatePortable_LocalFile(t *testing.T) {
	b := &Blueprint{
		Services: []Ref{
			{ID: "api", Ref: "acme/api 1.0.0"},
			{ID: "web", Ref: "file:dist/web.tar.zst"},
		},
	}
	if err := b.ValidatePortable(); !errors.Is(err, ErrNotPortable) {
		t.Errorf("ValidatePortable() = %v, want %v", err, ErrNotPortable)
	}
}

func TestBlueprintServiceAccessors(t *testing.T) {
	b := &Blueprint{}

	if err := b.AddService(Ref{
		ID:  "a",
		Ref: "ns/name 1.0.0",
	}); err != nil {
		t.Fatalf("AddService: %v", err)
	}
	if got := b.Service("a"); got == nil || got.ID != "a" {
		t.Fatalf("Service(a) = %v, want ref a", got)
	}
	if b.Service("missing") != nil {
		t.Fatal("Service(missing) should be nil")
	}
	if err := b.AddService(Ref{
		ID:  "a",
		Ref: "ns/name 1.0.0",
	}); !errors.Is(err, ErrServiceExists) {
		t.Fatalf("duplicate AddService = %v, want ErrServiceExists", err)
	}

	if err := b.RemoveService("a"); err != nil {
		t.Fatalf("RemoveService: %v", err)
	}
	if b.Service("a") != nil {
		t.Fatal("service a should be removed")
	}
	if err := b.RemoveService("a"); !errors.Is(err, ErrServiceNotFound) {
		t.Fatalf("RemoveService(missing) = %v, want ErrServiceNotFound", err)
	}
}

func TestBlueprintEnvironmentAccessors(t *testing.T) {
	b := &Blueprint{}

	if err := b.AddEnvironment(Environment{ID: "prod"}); err != nil {
		t.Fatalf("AddEnvironment: %v", err)
	}
	if got := b.Environment("prod"); got == nil || got.ID != "prod" {
		t.Fatalf("Environment(prod) = %v, want prod", got)
	}
	if b.Environment("missing") != nil {
		t.Fatal("Environment(missing) should be nil")
	}
	if err := b.AddEnvironment(Environment{ID: "prod"}); !errors.Is(err, ErrEnvironmentExists) {
		t.Fatalf("duplicate AddEnvironment = %v, want ErrEnvironmentExists", err)
	}

	if err := b.RemoveEnvironment("prod"); err != nil {
		t.Fatalf("RemoveEnvironment: %v", err)
	}
	if b.Environment("prod") != nil {
		t.Fatal("environment prod should be removed")
	}
	if err := b.RemoveEnvironment("prod"); !errors.Is(err, ErrEnvironmentNotFound) {
		t.Fatalf("RemoveEnvironment(missing) = %v, want ErrEnvironmentNotFound", err)
	}
}

func TestBlueprintValidate(t *testing.T) {
	cases := []struct {
		name   string
		bp     Blueprint
		reason string // Empty when the blueprint is valid.
	}{
		{"empty", Blueprint{}, ""},
		{
			"valid",
			Blueprint{
				Services: []Ref{
					{ID: "api", Ref: "ns/api 1.0.0"},
				},
				Gateway: Gateway{
					Routes: []Route{
						{Pattern: "/api", Service: "api"},
					},
				},
				Environments: []Environment{
					{ID: "prod"},
				},
			},
			"",
		},
		{
			"invalid service ref",
			Blueprint{
				Services: []Ref{
					{ID: "api", Ref: ""},
				},
			},
			"the ref names no resource (at service 1)",
		},
		{
			"missing service id",
			Blueprint{
				Services: []Ref{
					{Ref: "ns/api 1.0.0"},
				},
			},
			`the service with ref "ns/api 1.0.0" has no ID`,
		},
		{
			"duplicate service id",
			Blueprint{
				Services: []Ref{
					{ID: "api", Ref: "ns/api 1.0.0"},
					{ID: "api", Ref: "ns/api 2.0.0"},
				},
			},
			`service ID "api" appears more than once`,
		},
		{
			"route references unknown service",
			Blueprint{
				Gateway: Gateway{
					Routes: []Route{
						{Pattern: "/x", Service: "ghost"},
					},
				},
			},
			`route "/x" names service "ghost", which the blueprint does not have`,
		},
		{
			"invalid gateway route",
			Blueprint{
				Services: []Ref{
					{ID: "api", Ref: "ns/api 1.0.0"},
				},
				Gateway: Gateway{
					Routes: []Route{
						{Pattern: "bad", Service: "api"},
					},
				},
			},
			`route pattern "bad" must start with a slash and contain only letters, digits, and the characters -._~/`,
		},
		{
			"invalid environment",
			Blueprint{
				Environments: []Environment{
					{ID: "Bad"},
				},
			},
			fmt.Sprintf("environment ID %q must be %s", "Bad", idRule),
		},
		{
			"duplicate environment id",
			Blueprint{
				Environments: []Environment{
					{ID: "prod"},
					{ID: "prod"},
				},
			},
			`environment ID "prod" appears more than once`,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := c.bp.Validate()
			if c.reason == "" {
				if err != nil {
					t.Fatalf("Blueprint.Validate() = %v, want nil", err)
				}
				return
			}
			if !errors.Is(err, ErrInvalidBlueprint) || crex.Reason(err) != c.reason {
				t.Fatalf("Blueprint.Validate() = %v, want %v with reason %q", err, ErrInvalidBlueprint, c.reason)
			}
		})
	}
}
