package containerd

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	containerd "github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/core/leases"
	"github.com/containerd/containerd/v2/core/snapshots"
	"github.com/opencontainers/image-spec/identity"

	"github.com/cruciblehq/crux/agent"
)

func unpackedTestImage(t *testing.T, a *Agent, files map[string]string) containerd.Image {
	t.Helper()
	img, err := a.unpackedImage(context.Background(), agent.ImageID(importTestImage(t, a, files).Name()))
	if err != nil {
		t.Fatalf("unpackedImage() = %v", err)
	}
	return img
}

func TestUnpackedImage(t *testing.T) {
	a := testContainerdAgent(t)
	img := unpackedTestImage(t, a, map[string]string{"hello": "hi"})
	unpacked, err := img.IsUnpacked(context.Background(), overlayfsSnapshotter)
	if err != nil || !unpacked {
		t.Errorf("IsUnpacked() = %v, %v, want true, nil", unpacked, err)
	}
}

func TestUnpackedImageNotFound(t *testing.T) {
	a := testContainerdAgent(t)
	_, err := a.unpackedImage(context.Background(), "sha256:0000000000000000000000000000000000000000000000000000000000000000")
	if !errors.Is(err, agent.ErrImageNotFound) {
		t.Errorf("unpackedImage() = %v, want %v", err, agent.ErrImageNotFound)
	}
}

func TestLeasedSnapshot(t *testing.T) {
	a := testContainerdAgent(t)
	ctx := context.Background()
	img := unpackedTestImage(t, a, map[string]string{"hello": "hi"})
	ids := idBlock(firstID)
	lease, key, err := a.leasedSnapshot(ctx, img, ids)
	if err != nil {
		t.Fatalf("leasedSnapshot() = %v", err)
	}
	info, err := a.conn.SnapshotService(overlayfsSnapshotter).Stat(ctx, key)
	if err != nil {
		t.Fatalf("Stat() = %v", err)
	}
	diffIDs, err := img.RootFS(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if want := identity.ChainID(diffIDs).String(); info.Kind != snapshots.KindActive || info.Parent != want {
		t.Errorf("snapshot = %v with parent %q, want an active snapshot with parent %q", info.Kind, info.Parent, want)
	}
	for k, v := range ids.snapshotLabels() {
		if info.Labels[k] != v {
			t.Errorf("label %s = %q, want %q", k, info.Labels[k], v)
		}
	}
	held, err := a.conn.LeasesService().ListResources(ctx, lease)
	if err != nil {
		t.Fatalf("ListResources() = %v", err)
	}
	if !slices.ContainsFunc(held, func(r leases.Resource) bool { return r.ID == key }) {
		t.Errorf("lease resources = %v, want snapshot %s", held, key)
	}
}

func TestLeasedSnapshotWithoutLayers(t *testing.T) {
	a := testContainerdAgent(t)
	ctx := context.Background()
	img := unpackedTestImage(t, a, nil)
	_, key, err := a.leasedSnapshot(ctx, img, idBlock(firstID))
	if err != nil {
		t.Fatalf("leasedSnapshot() = %v", err)
	}
	sn := a.conn.SnapshotService(overlayfsSnapshotter)
	info, err := sn.Stat(ctx, key)
	if err != nil {
		t.Fatalf("Stat() = %v", err)
	}
	if !strings.HasSuffix(info.Parent, emptySnapshotSuffix) {
		t.Fatalf("parent = %q, want an empty snapshot", info.Parent)
	}
	parent, err := sn.Stat(ctx, info.Parent)
	if err != nil {
		t.Fatalf("Stat() of the parent = %v", err)
	}
	if parent.Kind != snapshots.KindCommitted {
		t.Errorf("parent = %v, want a committed snapshot", parent.Kind)
	}
}
