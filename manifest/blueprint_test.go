package manifest

import (
	"errors"
	"fmt"
	"testing"

	"github.com/cruciblehq/crux/crex"
)

func TestBlueprintValidate_DuplicateServiceReason(t *testing.T) {
	b := &Blueprint{
		Services: []ServiceRef{
			{Ref: Ref{ID: "api", Ref: "acme/api 1.0.0"}},
			{Ref: Ref{ID: "api", Ref: "acme/web 1.0.0"}},
		},
	}
	const want = `service ID "api" appears more than once`
	if got := crex.Reason(b.Validate()); got != want {
		t.Errorf("Reason() = %q, want %q", got, want)
	}
}

func TestBlueprintValidatePortable(t *testing.T) {
	b := &Blueprint{
		Services: []ServiceRef{
			{Ref: Ref{ID: "api", Ref: "acme/api 1.0.0"}},
		},
	}
	if err := b.ValidatePortable(); err != nil {
		t.Errorf("ValidatePortable() = %v, want nil", err)
	}
}

func TestBlueprintValidatePortable_LocalFile(t *testing.T) {
	b := &Blueprint{
		Services: []ServiceRef{
			{Ref: Ref{ID: "api", Ref: "acme/api 1.0.0"}},
			{Ref: Ref{ID: "web", Ref: "file:dist/web.tar.zst"}},
		},
	}
	if err := b.ValidatePortable(); !errors.Is(err, ErrNotPortable) {
		t.Errorf("ValidatePortable() = %v, want %v", err, ErrNotPortable)
	}
}

func TestBlueprintServiceAccessors(t *testing.T) {
	b := &Blueprint{}

	if err := b.AddService(ServiceRef{
		Ref: Ref{
			ID:  "a",
			Ref: "ns/name 1.0.0",
		},
	}); err != nil {
		t.Fatalf("AddService: %v", err)
	}
	if got := b.FindService("a"); got == nil || got.ID != "a" {
		t.Fatalf("FindService(a) = %v, want ref a", got)
	}
	if b.FindService("missing") != nil {
		t.Fatal("FindService(missing) should be nil")
	}
	if err := b.AddService(ServiceRef{
		Ref: Ref{
			ID:  "a",
			Ref: "ns/name 1.0.0",
		},
	}); !errors.Is(err, ErrServiceExists) {
		t.Fatalf("duplicate AddService = %v, want ErrServiceExists", err)
	}

	if err := b.RemoveService("a"); err != nil {
		t.Fatalf("RemoveService: %v", err)
	}
	if b.FindService("a") != nil {
		t.Fatal("service a should be removed")
	}
	if err := b.RemoveService("a"); !errors.Is(err, ErrServiceNotFound) {
		t.Fatalf("RemoveService(missing) = %v, want ErrServiceNotFound", err)
	}
}

func TestBlueprintEnvAccessors(t *testing.T) {
	b := &Blueprint{}

	if err := b.AddEnv(Env{ID: "prod"}); err != nil {
		t.Fatalf("AddEnv: %v", err)
	}
	if got := b.FindEnv("prod"); got == nil || got.ID != "prod" {
		t.Fatalf("FindEnv(prod) = %v, want prod", got)
	}
	if b.FindEnv("missing") != nil {
		t.Fatal("FindEnv(missing) should be nil")
	}
	if err := b.AddEnv(Env{ID: "prod"}); !errors.Is(err, ErrEnvExists) {
		t.Fatalf("duplicate AddEnv = %v, want ErrEnvExists", err)
	}

	if err := b.RemoveEnv("prod"); err != nil {
		t.Fatalf("RemoveEnv: %v", err)
	}
	if b.FindEnv("prod") != nil {
		t.Fatal("environment prod should be removed")
	}
	if err := b.RemoveEnv("prod"); !errors.Is(err, ErrEnvNotFound) {
		t.Fatalf("RemoveEnv(missing) = %v, want ErrEnvNotFound", err)
	}
}

func TestBlueprintValidate_BindingToUnknownService(t *testing.T) {
	bp := Blueprint{
		Services: []ServiceRef{
			{Ref: Ref{ID: "app", Ref: "ns/app 1.0.0"}, Bindings: map[string]Binding{"db": {Service: "database"}}},
		},
	}
	err := bp.Validate()
	if !errors.Is(err, ErrInvalidBlueprint) {
		t.Fatalf("Validate() = %v, want %v", err, ErrInvalidBlueprint)
	}
	if got, want := crex.Reason(err), `service "app" binds dependency "db" to service "database", which the blueprint does not have`; got != want {
		t.Errorf("reason = %q, want %q", got, want)
	}
}

func TestBlueprintValidate_BindingToItself(t *testing.T) {
	bp := Blueprint{
		Services: []ServiceRef{
			{Ref: Ref{ID: "app", Ref: "ns/app 1.0.0"}, Bindings: map[string]Binding{"db": {Service: "app"}}},
		},
	}
	if err := bp.Validate(); !errors.Is(err, ErrInvalidBlueprint) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidBlueprint)
	}
}

func TestBlueprintValidate_Binding(t *testing.T) {
	bp := Blueprint{
		Services: []ServiceRef{
			{Ref: Ref{ID: "database", Ref: "ns/db 1.0.0"}},
			{Ref: Ref{ID: "app", Ref: "ns/app 1.0.0"}, Bindings: map[string]Binding{"db": {Service: "database"}}},
		},
	}
	if err := bp.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestBlueprintValidate_ServiceBoundTwice(t *testing.T) {
	bp := Blueprint{
		Services: []ServiceRef{
			{Ref: Ref{ID: "database", Ref: "ns/db 1.0.0"}},
			{Ref: Ref{ID: "app", Ref: "ns/app 1.0.0"}, Bindings: map[string]Binding{"db": {Service: "database"}}},
			{Ref: Ref{ID: "report", Ref: "ns/report 1.0.0"}, Bindings: map[string]Binding{"store": {Service: "database"}}},
		},
	}
	err := bp.Validate()
	if !errors.Is(err, ErrInvalidBlueprint) {
		t.Fatalf("Validate() = %v, want %v", err, ErrInvalidBlueprint)
	}
	if got, want := crex.Reason(err), `service "database" is bound by dependency "db" of service "app" and by dependency "store" of service "report"`; got != want {
		t.Errorf("reason = %q, want %q", got, want)
	}
}

func TestBlueprintValidate_ServiceBoundTwiceByOneService(t *testing.T) {
	bp := Blueprint{
		Services: []ServiceRef{
			{Ref: Ref{ID: "database", Ref: "ns/db 1.0.0"}},
			{Ref: Ref{ID: "app", Ref: "ns/app 1.0.0"}, Bindings: map[string]Binding{"db": {Service: "database"}, "store": {Service: "database"}}},
		},
	}
	if err := bp.Validate(); !errors.Is(err, ErrInvalidBlueprint) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidBlueprint)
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
				Services: []ServiceRef{
					{Ref: Ref{ID: "api", Ref: "ns/api 1.0.0"}},
				},
				Gateway: Gateway{
					Routes: []Route{
						{Pattern: "/api", Service: "api"},
					},
				},
				Envs: []Env{
					{ID: "prod"},
				},
			},
			"",
		},
		{
			"invalid service ref",
			Blueprint{
				Services: []ServiceRef{
					{Ref: Ref{ID: "api", Ref: ""}},
				},
			},
			"the reference names no resource (at service 1)",
		},
		{
			"missing service id",
			Blueprint{
				Services: []ServiceRef{
					{Ref: Ref{Ref: "ns/api 1.0.0"}},
				},
			},
			`the service with reference "ns/api 1.0.0" has no ID (at service 1)`,
		},
		{
			"duplicate service id",
			Blueprint{
				Services: []ServiceRef{
					{Ref: Ref{ID: "api", Ref: "ns/api 1.0.0"}},
					{Ref: Ref{ID: "api", Ref: "ns/api 2.0.0"}},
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
				Services: []ServiceRef{
					{Ref: Ref{ID: "api", Ref: "ns/api 1.0.0"}},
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
				Envs: []Env{
					{ID: "Bad"},
				},
			},
			fmt.Sprintf("environment ID %q must be %s", "Bad", IDRule),
		},
		{
			"duplicate environment id",
			Blueprint{
				Envs: []Env{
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
