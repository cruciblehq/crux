package cli

import (
	"errors"
	"testing"

	"github.com/cruciblehq/spec/manifest"
	"github.com/cruciblehq/spec/reference"
	"github.com/cruciblehq/spec/registry"
)

func localPlan(compute map[string]manifest.Compute) *manifest.Plan {
	return &manifest.Plan{
		Infrastructure: manifest.Infrastructure{
			Compute: compute,
		},
	}
}

func TestDeployTarget(t *testing.T) {
	c := &DeployCmd{Provider: "local"}
	p := localPlan(map[string]manifest.Compute{
		"default": {Type: manifest.ComputeTypeLocal},
	})
	computeID, instance, err := c.target(p)
	if err != nil {
		t.Fatal(err)
	}
	if computeID != "default" || instance == "" {
		t.Errorf("target() = %q, %q, want default and the local instance", computeID, instance)
	}
}

func TestDeployTarget_OtherProvider(t *testing.T) {
	c := &DeployCmd{Provider: "aws"}
	p := localPlan(map[string]manifest.Compute{
		"default": {Type: manifest.ComputeTypeLocal},
	})
	if _, _, err := c.target(p); err == nil {
		t.Error("target() = nil, want error")
	}
}

func TestDeployTarget_NoLocalCompute(t *testing.T) {
	c := &DeployCmd{Provider: "local"}
	p := localPlan(map[string]manifest.Compute{
		"web": {Type: manifest.ComputeTypeAWS},
	})
	if _, _, err := c.target(p); err == nil {
		t.Error("target() = nil, want error")
	}
}

func testSource(t *testing.T) registry.Source {
	t.Helper()
	src, err := registry.NewSource(reference.MustParseRegistry("https://hub.example.com"), "acme", t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	return src
}

func TestAdmitServices_LocalResourceRefused(t *testing.T) {
	src := testSource(t).WithoutLocalResources()
	err := admitServices(src, []manifest.Ref{
		{ID: "api", Ref: "acme/api 1.0.0"},
		{ID: "web", Ref: "file:///srv/web.tar.zst"},
	})
	if !errors.Is(err, registry.ErrUnsupportedLocalResource) {
		t.Errorf("admitServices() = %v, want %v", err, registry.ErrUnsupportedLocalResource)
	}
}

func TestAdmitServices_LocalResourceAllowed(t *testing.T) {
	if err := admitServices(testSource(t), []manifest.Ref{
		{ID: "web", Ref: "file:///srv/web.tar.zst"},
	}); err != nil {
		t.Errorf("admitServices() = %v, want nil", err)
	}
}

func TestAdmitServices_RegistryOnly(t *testing.T) {
	if err := admitServices(testSource(t).WithoutLocalResources(), []manifest.Ref{
		{ID: "api", Ref: "acme/api 1.0.0"},
	}); err != nil {
		t.Errorf("admitServices() = %v, want nil", err)
	}
}

func TestResourceID(t *testing.T) {
	if got := resourceID("acme/api"); got != "api" {
		t.Errorf("resourceID() = %q, want %q", got, "api")
	}
	if got := resourceID("api"); got != "api" {
		t.Errorf("resourceID() = %q, want %q", got, "api")
	}
}
