package blueprint

import (
	"errors"
	"testing"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest"
	"github.com/cruciblehq/crux/manifest/bundle"
)

// The registry is unreachable, so the type of the resource req names comes
// only from the prefilled resources.
func testBinder(t *testing.T, req, typ string) (*binder, []manifest.ServiceRef) {
	t.Helper()
	src := unreachableSource(t)
	ref, err := src.Parse(string(manifest.TypeInterface), req)
	if err != nil {
		t.Fatal(err)
	}
	services := []manifest.ServiceRef{
		{Ref: manifest.Ref{ID: "database", Ref: "crucible/postgres 0.3.0"}},
		{Ref: manifest.Ref{ID: "app", Ref: "ns/app 1.0.0"}, Bindings: map[string]manifest.Binding{"db": {Service: "database"}}},
	}
	b := &binder{
		src: src,
		services: map[string]serviceResult{
			"database": {
				service: bundle.Service{
					ID: "database",
					Ingress: manifest.Ingress{
						"sql":     {Number: 5432, Protocol: manifest.ProtocolTCP},
						"metrics": {Number: 9187, Protocol: manifest.ProtocolTCP},
					},
				},
				resource: manifest.Resource{
					Type:    manifest.TypeService,
					Name:    "crucible/postgres",
					Version: "0.3.0",
				},
				cfg: &manifest.Service{
					Implements: []string{"crucible/postgres-interface 0.2.0"},
				},
			},
			"app": {
				service: bundle.Service{
					ID: "app",
				},
				cfg: &manifest.Service{
					Requires: map[string]manifest.Requirement{
						"db": {Ref: req, Description: "Stores orders."},
					},
				},
			},
		},
		interfaces: postgresInterface(),
		resources: resourceSet{
			ref.String(): {Type: typ},
		},
	}
	return b, services
}

func TestBindAllInterface(t *testing.T) {
	b, services := testBinder(t, "crucible/postgres-interface ^0.2", "interface")
	got, err := b.bindAll(t.Context(), services)
	if err != nil {
		t.Fatalf("bindAll() = %v", err)
	}
	binding := got["app"]["db"]
	if binding.Service != "database" || len(binding.Ports) != 1 || binding.Ports[0] != "sql" {
		t.Errorf("binding of app's db = %+v, want database and its sql port", binding)
	}
	if _, ok := got["database"]; ok {
		t.Errorf("bindings of database = %v, want none", got["database"])
	}
}

func TestBindAllService(t *testing.T) {
	b, services := testBinder(t, "crucible/postgres ^0.3", "service")
	got, err := b.bindAll(t.Context(), services)
	if err != nil {
		t.Fatalf("bindAll() = %v", err)
	}
	binding := got["app"]["db"]
	if binding.Service != "database" || len(binding.Ports) != 2 || binding.Ports[0] != "metrics" || binding.Ports[1] != "sql" {
		t.Errorf("binding of app's db = %+v, want database and all its ports", binding)
	}
}

func TestBindAllServiceOtherName(t *testing.T) {
	b, services := testBinder(t, "crucible/mysql ^0.3", "service")
	_, err := b.bindAll(t.Context(), services)
	if !errors.Is(err, ErrBuildPlan) {
		t.Fatalf("bindAll() = %v, want %v", err, ErrBuildPlan)
	}
	if got, want := crex.Reason(err), `service "database", bound to dependency "db" of service "app", is crucible/postgres where crucible/mysql is required`; got != want {
		t.Errorf("reason = %q, want %q", got, want)
	}
}

func TestBindAllServiceOtherVersion(t *testing.T) {
	b, services := testBinder(t, "crucible/postgres ^1.0", "service")
	_, err := b.bindAll(t.Context(), services)
	if !errors.Is(err, ErrBuildPlan) {
		t.Fatalf("bindAll() = %v, want %v", err, ErrBuildPlan)
	}
	if got, want := crex.Reason(err), `service "database", bound to dependency "db" of service "app", has version 0.3.0, which ^1.0 does not accept`; got != want {
		t.Errorf("reason = %q, want %q", got, want)
	}
}

func TestBindAllOtherType(t *testing.T) {
	b, services := testBinder(t, "crucible/postgres-widget ^0.3", "widget")
	_, err := b.bindAll(t.Context(), services)
	if !errors.Is(err, ErrBuildPlan) {
		t.Fatalf("bindAll() = %v, want %v", err, ErrBuildPlan)
	}
	if got, want := crex.Reason(err), `dependency "db" of service "app" names a widget, which is neither an interface nor a service`; got != want {
		t.Errorf("reason = %q, want %q", got, want)
	}
}

func TestBindAllUnbound(t *testing.T) {
	b, services := testBinder(t, "crucible/postgres-interface ^0.2", "interface")
	services[1].Bindings = nil
	_, err := b.bindAll(t.Context(), services)
	if !errors.Is(err, ErrBuildPlan) {
		t.Fatalf("bindAll() = %v, want %v", err, ErrBuildPlan)
	}
	if got, want := crex.Reason(err), `dependency "db" of service "app" is not bound`; got != want {
		t.Errorf("reason = %q, want %q", got, want)
	}
}

func TestBindAllUndeclared(t *testing.T) {
	b, services := testBinder(t, "crucible/postgres-interface ^0.2", "interface")
	services[1].Bindings["cache"] = manifest.Binding{Service: "database"}
	_, err := b.bindAll(t.Context(), services)
	if got, want := crex.Reason(err), `service "app" binds dependency "cache", which it does not declare`; got != want {
		t.Errorf("reason = %q, want %q", got, want)
	}
}

func TestBindAllNotImplemented(t *testing.T) {
	b, services := testBinder(t, "crucible/postgres-interface ^0.2", "interface")
	b.services["database"].cfg.Implements = []string{"crucible/postgres-interface 1.0.0"}
	_, err := b.bindAll(t.Context(), services)
	if got, want := crex.Reason(err), `service "database", bound to dependency "db" of service "app", does not implement crucible/postgres-interface ^0.2`; got != want {
		t.Errorf("reason = %q, want %q", got, want)
	}
}
