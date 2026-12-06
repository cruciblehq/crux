package cli

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/cruciblehq/spec/agent"
	"github.com/cruciblehq/spec/manifest"
	"github.com/cruciblehq/spec/reference"
	"github.com/cruciblehq/spec/registry"
)

// Methods it does not override panic through the nil embedded interface.
type fakeAgent struct {
	agent.Agent
	started map[manifest.BlueprintID]bool
	calls   []string
}

func (f *fakeAgent) ListBlueprints(context.Context) ([]manifest.BlueprintID, error) {
	var ids []manifest.BlueprintID
	for id := range f.started {
		ids = append(ids, id)
	}
	slices.SortFunc(ids, manifest.BlueprintID.Compare)
	return ids, nil
}

func (f *fakeAgent) ReadBlueprint(_ context.Context, id manifest.BlueprintID) (agent.Blueprint, error) {
	started, ok := f.started[id]
	if !ok {
		return agent.Blueprint{}, agent.ErrBlueprintNotFound
	}
	return agent.Blueprint{ID: id, Started: started}, nil
}

func (f *fakeAgent) StopBlueprint(_ context.Context, id manifest.BlueprintID) error {
	f.calls = append(f.calls, "stop "+id.String())
	f.started[id] = false
	return nil
}

func (f *fakeAgent) RemoveBlueprint(_ context.Context, id manifest.BlueprintID) error {
	if f.started[id] {
		return agent.ErrBlueprintStarted
	}
	f.calls = append(f.calls, "remove "+id.String())
	delete(f.started, id)
	return nil
}

func TestRemoveBlueprints(t *testing.T) {
	old := manifest.BlueprintID{Name: "acme/shop", Version: "1.0.0"}
	current := manifest.BlueprintID{Name: "acme/shop", Version: "1.1.0"}
	other := manifest.BlueprintID{Name: "acme/blog", Version: "1.0.0"}
	a := &fakeAgent{
		started: map[manifest.BlueprintID]bool{
			old:     false,
			current: true,
			other:   true,
		},
	}
	removed, err := removeBlueprints(context.Background(), a, "acme/shop")
	if err != nil {
		t.Fatal(err)
	}
	if removed != 2 {
		t.Errorf("removed = %d, want 2", removed)
	}
	want := []string{"remove acme.shop.1.0.0", "stop acme.shop.1.1.0", "remove acme.shop.1.1.0"}
	if !slices.Equal(a.calls, want) {
		t.Errorf("calls = %v, want %v", a.calls, want)
	}
	if _, ok := a.started[other]; !ok {
		t.Error("acme/blog was removed, want it kept")
	}
}

func TestRemoveBlueprints_NoneDeployed(t *testing.T) {
	a := &fakeAgent{started: map[manifest.BlueprintID]bool{}}
	removed, err := removeBlueprints(context.Background(), a, "acme/shop")
	if err != nil {
		t.Fatal(err)
	}
	if removed != 0 {
		t.Errorf("removed = %d, want 0", removed)
	}
}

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
