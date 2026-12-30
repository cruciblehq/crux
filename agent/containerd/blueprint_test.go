package containerd

import (
	"context"
	"errors"
	"testing"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/manifest"
	"github.com/cruciblehq/crux/manifest/bundle"
)

var testBlueprintID = bundle.BlueprintID{
	Name:    "acme/shop",
	Version: "1.2.3",
}

func testInfo() agent.BlueprintInfo {
	return agent.BlueprintInfo{
		Compute: "c1",
		Services: []bundle.Service{
			{ID: "api", Ref: "acme/api 1.0.0 sha256:abc"},
		},
		Envs: map[string]manifest.Env{
			"prod": {ID: "prod", Vars: map[string]string{"KEY": "value"}},
		},
		Slices: map[string]bundle.Slice{"s1": {
			Compute: "c1",
			Replicas: []bundle.Replica{{
				ID:      "api-7f3k",
				Service: "api",
				Env:     "prod",
				Workers: []bundle.Worker{
					{Name: "main"},
				},
			}},
		}},
	}
}

func testBlueprint(t *testing.T, c *Agent, imgs map[string]agent.ImageID) *blueprint {
	t.Helper()
	ns, err := c.blueprintNamespace(testBlueprintID)
	if err != nil {
		t.Fatal(err)
	}
	return c.newBlueprint(testBlueprintID, ns, testInfo(), imgs)
}

func addBlueprint(t *testing.T, c *Agent, running bool) *blueprint {
	t.Helper()
	b := testBlueprint(t, c, map[string]agent.ImageID{"api": "sha256:def"})
	b.running = running
	c.blueprints[testBlueprintID] = b
	return b
}

func TestNewBlueprintLayout(t *testing.T) {
	c := testAgent(t)
	b := testBlueprint(t, c, nil)
	if b.namespace != "crux.acme.shop.1.2.3" {
		t.Errorf("namespace = %q, want %q", b.namespace, "crux.acme.shop.1.2.3")
	}
	if b.running {
		t.Error("running = true, want false")
	}
	if len(b.replicas) != 1 {
		t.Fatalf("replicas = %d, want 1", len(b.replicas))
	}
	if b.replicas[0].cgroup != "/crux.acme.shop.1.2.3/s1" {
		t.Errorf("cgroup = %q, want %q", b.replicas[0].cgroup, "/crux.acme.shop.1.2.3/s1")
	}
	if got, want := b.replicas[0].stations[0].cgroup, "/crux.acme.shop.1.2.3/s1/api-7f3k/main"; got != want {
		t.Errorf("worker cgroup = %q, want %q", got, want)
	}
	w := b.replicas[0].stations[0]
	if w.opts.Env["KEY"] != "value" {
		t.Errorf("worker environment variable KEY = %q, want %q", w.opts.Env["KEY"], "value")
	}
}

func TestNewBlueprintKeepsImages(t *testing.T) {
	c := testAgent(t)
	imgs := map[string]agent.ImageID{"api": "sha256:def"}
	b := testBlueprint(t, c, imgs)
	if b.images["api"] != "sha256:def" {
		t.Errorf("images[api] = %q, want %q", b.images["api"], "sha256:def")
	}
	b.images["api"] = "sha256:other"
	if imgs["api"] != "sha256:def" {
		t.Errorf("caller images[api] = %q, want %q", imgs["api"], "sha256:def")
	}
}

func TestCreateBlueprintRejectsInvalidID(t *testing.T) {
	c := testAgent(t)
	err := c.CreateBlueprint(context.Background(), bundle.BlueprintID{
		Name:    "shop",
		Version: "1.0.0",
	}, testInfo())
	if !errors.Is(err, bundle.ErrInvalidBlueprintID) {
		t.Errorf("CreateBlueprint() = %v, want %v", err, bundle.ErrInvalidBlueprintID)
	}
}

func TestBlueprintState(t *testing.T) {
	c := testAgent(t)
	b := addBlueprint(t, c, true)
	b.replicas[0].stations[0].running = true
	b.replicas[0].stations[0].restarts = 2

	st := b.state(true)
	if st.ID != testBlueprintID {
		t.Errorf("ID = %v, want %v", st.ID, testBlueprintID)
	}
	if !st.Running {
		t.Error("Running = false, want true")
	}
	if len(st.Replicas) != 1 {
		t.Fatalf("replicas = %d, want 1", len(st.Replicas))
	}
	rs := st.Replicas[0]
	if rs.ID != "api-7f3k" || rs.Service != "api" || rs.Slice != "s1" {
		t.Errorf("replica = %+v, want api-7f3k of api in s1", rs)
	}
	if len(rs.Workers) != 1 {
		t.Fatalf("workers = %d, want 1", len(rs.Workers))
	}
	ws := rs.Workers[0]
	if ws.Name != "main" || ws.Image != "sha256:def" || !ws.Running || ws.Restarts != 2 {
		t.Errorf("worker = %+v, want main running sha256:def with 2 restarts", ws)
	}
}

func TestBlueprintRecord(t *testing.T) {
	c := testAgent(t)
	b := addBlueprint(t, c, false)
	rec := b.record(true)
	if rec.ID != testBlueprintID {
		t.Errorf("ID = %v, want %v", rec.ID, testBlueprintID)
	}
	if !rec.Running {
		t.Error("Running = false, want true")
	}
	if rec.Images["api"] != "sha256:def" {
		t.Errorf("Images[api] = %q, want %q", rec.Images["api"], "sha256:def")
	}
}

func TestBlueprintNotFound(t *testing.T) {
	c := testAgent(t)
	if _, err := c.blueprint(testBlueprintID); !errors.Is(err, agent.ErrBlueprintNotFound) {
		t.Errorf("blueprint() = %v, want %v", err, agent.ErrBlueprintNotFound)
	}
}

func TestCreateBlueprintRejectsInvalidInfo(t *testing.T) {
	c := testAgent(t)
	info := testInfo()
	info.Compute = ""
	if err := c.CreateBlueprint(context.Background(), testBlueprintID, info); !errors.Is(err, agent.ErrInvalidBlueprintInfo) {
		t.Errorf("CreateBlueprint() = %v, want %v", err, agent.ErrInvalidBlueprintInfo)
	}
}

func TestCreateBlueprintExists(t *testing.T) {
	c := testAgent(t)
	addBlueprint(t, c, false)
	if err := c.CreateBlueprint(context.Background(), testBlueprintID, testInfo()); !errors.Is(err, agent.ErrBlueprintExists) {
		t.Errorf("CreateBlueprint() = %v, want %v", err, agent.ErrBlueprintExists)
	}
}

func TestCreateBlueprintClosed(t *testing.T) {
	c := testAgent(t)
	c.closed.Store(true)
	if err := c.CreateBlueprint(context.Background(), testBlueprintID, testInfo()); !errors.Is(err, agent.ErrClosed) {
		t.Errorf("CreateBlueprint() = %v, want %v", err, agent.ErrClosed)
	}
}

func TestStartBlueprintRunning(t *testing.T) {
	c := testAgent(t)
	addBlueprint(t, c, true)
	if err := c.StartBlueprint(context.Background(), testBlueprintID); !errors.Is(err, agent.ErrBlueprintRunning) {
		t.Errorf("StartBlueprint() = %v, want %v", err, agent.ErrBlueprintRunning)
	}
}

func TestStartBlueprintNotFound(t *testing.T) {
	c := testAgent(t)
	if err := c.StartBlueprint(context.Background(), testBlueprintID); !errors.Is(err, agent.ErrBlueprintNotFound) {
		t.Errorf("StartBlueprint() = %v, want %v", err, agent.ErrBlueprintNotFound)
	}
}

func TestStopBlueprintNotRunning(t *testing.T) {
	c := testAgent(t)
	addBlueprint(t, c, false)
	if err := c.StopBlueprint(context.Background(), testBlueprintID); !errors.Is(err, agent.ErrBlueprintNotRunning) {
		t.Errorf("StopBlueprint() = %v, want %v", err, agent.ErrBlueprintNotRunning)
	}
}

func TestStopBlueprintNotFound(t *testing.T) {
	c := testAgent(t)
	if err := c.StopBlueprint(context.Background(), testBlueprintID); !errors.Is(err, agent.ErrBlueprintNotFound) {
		t.Errorf("StopBlueprint() = %v, want %v", err, agent.ErrBlueprintNotFound)
	}
}

func TestReadBlueprint(t *testing.T) {
	c := testAgent(t)
	addBlueprint(t, c, true)
	got, err := c.ReadBlueprint(context.Background(), testBlueprintID)
	if err != nil {
		t.Fatalf("ReadBlueprint() = %v", err)
	}
	if got.ID != testBlueprintID {
		t.Errorf("ID = %v, want %v", got.ID, testBlueprintID)
	}
	if !got.Running {
		t.Error("Running = false, want true")
	}
}

func TestReadBlueprintNotFound(t *testing.T) {
	c := testAgent(t)
	if _, err := c.ReadBlueprint(context.Background(), testBlueprintID); !errors.Is(err, agent.ErrBlueprintNotFound) {
		t.Errorf("ReadBlueprint() = %v, want %v", err, agent.ErrBlueprintNotFound)
	}
}

func TestListBlueprintsOrdered(t *testing.T) {
	c := testAgent(t)
	c.blueprints[bundle.BlueprintID{
		Name:    "acme/shop",
		Version: "1.10.0",
	}] = &blueprint{}
	c.blueprints[bundle.BlueprintID{
		Name:    "acme/blog",
		Version: "1.0.0",
	}] = &blueprint{}
	c.blueprints[bundle.BlueprintID{
		Name:    "acme/shop",
		Version: "1.2.0",
	}] = &blueprint{}
	got, err := c.ListBlueprints(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []bundle.BlueprintID{
		{Name: "acme/blog", Version: "1.0.0"},
		{Name: "acme/shop", Version: "1.2.0"},
		{Name: "acme/shop", Version: "1.10.0"},
	}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Errorf("ListBlueprints() = %v, want %v", got, want)
	}
}

func TestDeleteBlueprintRunning(t *testing.T) {
	c := testAgent(t)
	addBlueprint(t, c, true)
	if err := c.DeleteBlueprint(context.Background(), testBlueprintID); !errors.Is(err, agent.ErrBlueprintRunning) {
		t.Errorf("DeleteBlueprint() = %v, want %v", err, agent.ErrBlueprintRunning)
	}
	if _, err := c.blueprint(testBlueprintID); err != nil {
		t.Errorf("blueprint() after a refused deletion = %v, want nil", err)
	}
}

func TestDeleteBlueprintNotFound(t *testing.T) {
	c := testAgent(t)
	if err := c.DeleteBlueprint(context.Background(), testBlueprintID); !errors.Is(err, agent.ErrBlueprintNotFound) {
		t.Errorf("DeleteBlueprint() = %v, want %v", err, agent.ErrBlueprintNotFound)
	}
}
