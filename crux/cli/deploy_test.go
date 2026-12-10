package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/cruciblehq/crux/spec/agent"
	"github.com/cruciblehq/crux/spec/manifest"
	"github.com/cruciblehq/crux/spec/reference"
	"github.com/cruciblehq/crux/spec/registry"
)

// Methods it does not override panic through the nil embedded interface.
type fakeAgent struct {
	agent.Agent
	started   map[manifest.BlueprintID]bool
	calls     []string
	createErr error
}

func newFakeAgent(started map[manifest.BlueprintID]bool) *fakeAgent {
	if started == nil {
		started = map[manifest.BlueprintID]bool{}
	}
	return &fakeAgent{started: started}
}

func (f *fakeAgent) CreateBlueprint(_ context.Context, id manifest.BlueprintID, _ agent.BlueprintInfo) error {
	if f.createErr != nil {
		return f.createErr
	}
	f.calls = append(f.calls, "create "+id.String())
	f.started[id] = false
	return nil
}

func (f *fakeAgent) StartBlueprint(_ context.Context, id manifest.BlueprintID) error {
	f.calls = append(f.calls, "start "+id.String())
	f.started[id] = true
	return nil
}

func (f *fakeAgent) ImportPackage(_ context.Context, r io.Reader) (string, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return "", err
	}
	f.calls = append(f.calls, "import "+string(data))
	return "sha256:0", nil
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

func TestDeployTo(t *testing.T) {
	a := newFakeAgent(nil)
	id := manifest.BlueprintID{Name: "acme/shop", Version: "1.0.0"}
	if err := deployTo(context.Background(), a, id, agent.BlueprintInfo{}); err != nil {
		t.Fatal(err)
	}
	want := []string{"create acme.shop.1.0.0", "start acme.shop.1.0.0"}
	if !slices.Equal(a.calls, want) {
		t.Errorf("calls = %v, want %v", a.calls, want)
	}
}

func TestDeployTo_ReplacesRunningVersion(t *testing.T) {
	old := manifest.BlueprintID{Name: "acme/shop", Version: "1.0.0"}
	a := newFakeAgent(map[manifest.BlueprintID]bool{old: true})
	id := manifest.BlueprintID{Name: "acme/shop", Version: "1.1.0"}
	if err := deployTo(context.Background(), a, id, agent.BlueprintInfo{}); err != nil {
		t.Fatal(err)
	}
	want := []string{"stop acme.shop.1.0.0", "remove acme.shop.1.0.0", "create acme.shop.1.1.0", "start acme.shop.1.1.0"}
	if !slices.Equal(a.calls, want) {
		t.Errorf("calls = %v, want %v", a.calls, want)
	}
}

func TestDeployTo_ImportsLocalPackages(t *testing.T) {
	path := filepath.Join(t.TempDir(), "web.tar.zst")
	if err := os.WriteFile(path, []byte("web"), 0o600); err != nil {
		t.Fatal(err)
	}
	info := agent.BlueprintInfo{
		Services: []manifest.Ref{
			{ID: "api", Ref: "acme/api 1.0.0"},
			{ID: "web", Ref: fmt.Sprintf("file://%s", path)},
		},
	}
	a := newFakeAgent(nil)
	id := manifest.BlueprintID{Name: "acme/shop", Version: "1.0.0"}
	if err := deployTo(context.Background(), a, id, info); err != nil {
		t.Fatal(err)
	}
	want := []string{"import web", "create acme.shop.1.0.0", "start acme.shop.1.0.0"}
	if !slices.Equal(a.calls, want) {
		t.Errorf("calls = %v, want %v", a.calls, want)
	}
}

func TestDeployTo_CreateFails(t *testing.T) {
	a := newFakeAgent(nil)
	a.createErr = agent.ErrBlueprintExists
	id := manifest.BlueprintID{Name: "acme/shop", Version: "1.0.0"}
	if err := deployTo(context.Background(), a, id, agent.BlueprintInfo{}); !errors.Is(err, agent.ErrBlueprintExists) {
		t.Errorf("deployTo() = %v, want %v", err, agent.ErrBlueprintExists)
	}
	if len(a.calls) != 0 {
		t.Errorf("calls = %v, want none, so nothing is started", a.calls)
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
