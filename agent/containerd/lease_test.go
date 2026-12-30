package containerd

import (
	"context"
	"errors"
	"testing"

	"github.com/cruciblehq/crux/agent"
)

func TestCreateLease(t *testing.T) {
	c := testAgent(t)

	id, err := c.CreateLease(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := c.leases[id]; !ok {
		t.Errorf("leases has no %q after CreateLease", id)
	}
}

func TestCreateLeaseClosed(t *testing.T) {
	c := testAgent(t)
	c.closed.Store(true)
	if _, err := c.CreateLease(context.Background()); !errors.Is(err, agent.ErrClosed) {
		t.Errorf("CreateLease() = %v, want %v", err, agent.ErrClosed)
	}
}

func TestDeleteLeaseNotFound(t *testing.T) {
	c := testAgent(t)
	if err := c.DeleteLease(context.Background(), "missing"); !errors.Is(err, agent.ErrLeaseNotFound) {
		t.Errorf("DeleteLease() = %v, want %v", err, agent.ErrLeaseNotFound)
	}
}

func TestDetachLeaseKeepsSharedImages(t *testing.T) {
	c := testAgent(t)
	id := addContainer(t, c, false)
	detached := c.containers[id].lease
	other, err := c.CreateLease(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	c.holdImage(detached, "sha256:own")
	c.holdImage(detached, "sha256:shared")
	c.holdImage(other, "sha256:shared")

	ctrs, imgs, err := c.detachLease(detached)
	if err != nil {
		t.Fatalf("detachLease() = %v, want nil", err)
	}

	if len(ctrs) != 1 || ctrs[0].id != id {
		t.Errorf("containers = %v, want [%s]", ctrs, id)
	}
	if len(imgs) != 1 || imgs[0] != "sha256:own" {
		t.Errorf("images = %v, want [sha256:own]", imgs)
	}
	if _, ok := c.leases[detached]; ok {
		t.Error("lease still known after detachLease")
	}
	if _, ok := c.containers[id]; ok {
		t.Error("container still known after detachLease")
	}
}

func TestImageHeld(t *testing.T) {
	c := testAgent(t)
	id, err := c.CreateLease(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	c.holdImage(id, "sha256:a")

	if !c.imageHeld("sha256:a") {
		t.Error("imageHeld(sha256:a) = false, want true")
	}
	if c.imageHeld("sha256:b") {
		t.Error("imageHeld(sha256:b) = true, want false")
	}
}

func TestUseImageMarksHoldingLeases(t *testing.T) {
	c := testAgent(t)
	id, err := c.CreateLease(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	c.holdImage(id, "sha256:a")

	release := c.useImage("sha256:a")
	if c.leases[id].inUse != 1 {
		t.Errorf("inUse = %d while the image is used, want 1", c.leases[id].inUse)
	}
	release()
	if c.leases[id].inUse != 0 {
		t.Errorf("inUse = %d after release, want 0", c.leases[id].inUse)
	}
}

func TestEndLease(t *testing.T) {
	c := testAgent(t)
	id, err := c.CreateLease(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	c.endLease(id)

	if _, ok := c.leases[id]; ok {
		t.Error("lease still known after endLease")
	}
}

func TestEndLeaseInUse(t *testing.T) {
	c := testAgent(t)
	id, err := c.CreateLease(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	release, err := c.useLease(id)
	if err != nil {
		t.Fatal(err)
	}

	c.endLease(id)
	if _, ok := c.leases[id]; !ok {
		t.Fatal("lease deleted while a request uses it")
	}
	if _, err := c.useLease(id); !errors.Is(err, agent.ErrLeaseNotFound) {
		t.Errorf("useLease() after endLease = %v, want %v", err, agent.ErrLeaseNotFound)
	}
	release()
	if _, ok := c.leases[id]; ok {
		t.Error("lease still known after its last request ended")
	}
}

func TestEndLeaseDeleted(t *testing.T) {
	c := testAgent(t)
	c.endLease("missing")
}
