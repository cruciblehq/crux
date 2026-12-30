//go:build linux

package containerd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	containerd "github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/pkg/namespaces"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/archive"
	"github.com/cruciblehq/crux/manifest"
	"github.com/cruciblehq/crux/manifest/bundle"
)

var testWorkerBlueprintID = bundle.BlueprintID{
	Name:    "test/shop",
	Version: "1.0.0",
}

// A blueprint with one replica of one service, whose worker is the test
// binary, waiting to be stopped. The service is a local bundle in the agent's
// cache.
func testWorkerBlueprint(t *testing.T, a *Agent) agent.BlueprintInfo {
	t.Helper()
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, manifest.ImageFile), programImageArchive(t), 0o644); err != nil {
		t.Fatal(err)
	}
	var bundleArchive bytes.Buffer
	if err := archive.Write(&bundleArchive, src, "", archive.Zstd); err != nil {
		t.Fatal(err)
	}
	digest, err := a.ImportBundle(context.Background(), &bundleArchive)
	if err != nil {
		t.Fatalf("ImportBundle() = %v", err)
	}
	return agent.BlueprintInfo{
		Compute: "c1",
		Services: []bundle.Service{
			{ID: "api", Ref: fmt.Sprintf("file:///unused/api.tar.zst %s", digest)},
		},
		Envs: map[string]manifest.Env{
			"prod": {ID: "prod", Vars: map[string]string{"KEY": "value"}},
		},
		Slices: map[string]bundle.Slice{"s1": {
			Compute: "c1",
			Replicas: []bundle.Replica{{
				ID:      "api-1",
				Service: "api",
				Env:     "prod",
				Workers: []bundle.Worker{
					{Name: "main", Profile: bundle.ProfileWorker},
				},
			}},
		}},
	}
}

func startTestBlueprint(t *testing.T, a *Agent) {
	t.Helper()
	ctx := context.Background()
	if err := a.CreateBlueprint(ctx, testWorkerBlueprintID, testWorkerBlueprint(t, a)); err != nil {
		t.Fatalf("CreateBlueprint() = %v", err)
	}
	if err := a.StartBlueprint(ctx, testWorkerBlueprintID); err != nil {
		t.Fatalf("StartBlueprint() = %v", err)
	}
}

func testStation(t *testing.T, a *Agent) (*blueprint, *station) {
	t.Helper()
	b, err := a.blueprint(testWorkerBlueprintID)
	if err != nil {
		t.Fatal(err)
	}
	return b, b.replicas[0].stations[0]
}

func checkWorkerRunning(t *testing.T, a *Agent, running bool) {
	t.Helper()
	bp, err := a.ReadBlueprint(context.Background(), testWorkerBlueprintID)
	if err != nil {
		t.Fatalf("ReadBlueprint() = %v", err)
	}
	if bp.Running != running || bp.Replicas[0].Workers[0].Running != running {
		t.Errorf("blueprint running = %v, worker running = %v, want %v", bp.Running, bp.Replicas[0].Workers[0].Running, running)
	}
}

func TestStartBlueprint(t *testing.T) {
	a := testOpenAgent(t)
	startTestBlueprint(t, a)
	checkWorkerRunning(t, a, true)
	b, w := testStation(t, a)
	status, err := w.ctr.task.Status(namespaces.WithNamespace(context.Background(), b.namespace))
	if err != nil {
		t.Fatalf("Status() = %v", err)
	}
	if status.Status != containerd.Running {
		t.Errorf("worker's task = %s, want %s", status.Status, containerd.Running)
	}
}

func TestStopBlueprint(t *testing.T) {
	a := testOpenAgent(t)
	startTestBlueprint(t, a)
	if err := a.StopBlueprint(context.Background(), testWorkerBlueprintID); err != nil {
		t.Fatalf("StopBlueprint() = %v", err)
	}
	checkWorkerRunning(t, a, false)
	if _, w := testStation(t, a); w.ctr != nil || w.socket != nil {
		t.Errorf("station holds container %v and socket %v, want neither", w.ctr, w.socket)
	}
}

func TestDeleteBlueprint(t *testing.T) {
	a := testOpenAgent(t)
	startTestBlueprint(t, a)
	ctx := context.Background()
	if err := a.StopBlueprint(ctx, testWorkerBlueprintID); err != nil {
		t.Fatalf("StopBlueprint() = %v", err)
	}
	if err := a.DeleteBlueprint(ctx, testWorkerBlueprintID); err != nil {
		t.Fatalf("DeleteBlueprint() = %v", err)
	}
	if _, err := a.ReadBlueprint(ctx, testWorkerBlueprintID); !errors.Is(err, agent.ErrBlueprintNotFound) {
		t.Errorf("ReadBlueprint() = %v, want %v", err, agent.ErrBlueprintNotFound)
	}
}
