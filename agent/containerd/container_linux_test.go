//go:build linux

package containerd

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/containerd/containerd/v2/core/snapshots"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/manifest/bundle"
)

// Registered with the agent, so methods that look containers up find it.
func testContainer(t *testing.T, a *Agent, files map[string]string) *container {
	t.Helper()
	useTestInstance(t, a)
	img := importTestImage(t, a, files)
	ctr, err := a.createContainer(context.Background(), agent.ImageID(img.Name()), agent.ExecOptions{}, idBlock(firstID), profileNone, placement{})
	if err != nil {
		t.Fatalf("createContainer() = %v", err)
	}
	t.Cleanup(func() {
		if err := ctr.delete(context.Background()); err != nil {
			t.Errorf("delete() = %v", err)
		}
	})
	a.mu.Lock()
	a.containers[ctr.id] = ctr
	a.mu.Unlock()
	return ctr
}

// A build container of a new lease, from an image of the test binary, which
// runs commands as their shell.
func testLeaseContainer(t *testing.T, a *Agent) (agent.LeaseID, agent.ImageID, agent.ContainerID) {
	t.Helper()
	ctx := context.Background()
	lease, err := a.CreateLease(ctx)
	if err != nil {
		t.Fatalf("CreateLease() = %v", err)
	}
	img, err := a.ImportImage(ctx, lease, bytes.NewReader(programImageArchive(t)))
	if err != nil {
		t.Fatalf("ImportImage() = %v", err)
	}
	id, err := a.CreateContainer(ctx, lease, img, bundle.ProfileBuild, agent.ExecOptions{Shell: testProgramPath})
	if err != nil {
		t.Fatalf("CreateContainer() = %v", err)
	}
	return lease, img, id
}

func TestDeleteContainer(t *testing.T) {
	a := testOpenAgent(t)
	_, _, id := testLeaseContainer(t, a)
	ctx := context.Background()
	if err := a.DeleteContainer(ctx, id); err != nil {
		t.Fatalf("DeleteContainer() = %v", err)
	}
	if _, err := a.ExecContainer(ctx, id, nil, nil, "exit 0", agent.ExecOptions{}); !errors.Is(err, agent.ErrContainerNotFound) {
		t.Errorf("ExecContainer() = %v, want %v", err, agent.ErrContainerNotFound)
	}
}

func TestPrune(t *testing.T) {
	a := testOpenAgent(t)
	testLeaseContainer(t, a)
	ctx := context.Background()
	if err := a.Prune(ctx); err != nil {
		t.Fatalf("Prune() = %v", err)
	}
	var active []string
	err := a.conn.SnapshotService(overlayfsSnapshotter).Walk(ctx, func(_ context.Context, info snapshots.Info) error {
		if info.Kind == snapshots.KindActive {
			active = append(active, info.Name)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("Walk() = %v", err)
	}
	if len(active) != 0 {
		t.Errorf("writable snapshots = %v, want none after Prune", active)
	}
	imgs, err := a.conn.ImageService().List(ctx)
	if err != nil {
		t.Fatalf("List() = %v", err)
	}
	if len(imgs) != 0 {
		t.Errorf("images = %d, want none after Prune", len(imgs))
	}
}
