package containerd

import (
	"context"
	"errors"
	"testing"

	containerd "github.com/containerd/containerd/v2/client"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest/bundle"
)

type runningTask struct {
	containerd.Task
}

func addContainer(t *testing.T, c *Agent, running bool) agent.ContainerID {
	t.Helper()
	lease, err := c.CreateLease(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ctr := &container{
		id:    "c1",
		lease: lease,
	}
	if running {
		ctr.task = runningTask{}
	}
	c.containers[ctr.id] = ctr
	c.leases[lease].containers[ctr.id] = struct{}{}
	return ctr.id
}

func TestContainerNotFound(t *testing.T) {
	c := testAgent(t)
	if _, _, err := c.container("missing"); !errors.Is(err, agent.ErrContainerNotFound) {
		t.Errorf("container() = %v, want %v", err, agent.ErrContainerNotFound)
	}
}

func TestCreateContainerClosed(t *testing.T) {
	c := testAgent(t)
	c.closed.Store(true)
	if _, err := c.CreateContainer(context.Background(), "l1", "sha256:def", bundle.ProfileNone, agent.ExecOptions{}); !errors.Is(err, agent.ErrClosed) {
		t.Errorf("CreateContainer() = %v, want %v", err, agent.ErrClosed)
	}
}

func TestCreateContainerLeaseNotFound(t *testing.T) {
	c := testAgent(t)
	if _, err := c.CreateContainer(context.Background(), "missing", "sha256:def", bundle.ProfileNone, agent.ExecOptions{}); !errors.Is(err, agent.ErrLeaseNotFound) {
		t.Errorf("CreateContainer() = %v, want %v", err, agent.ErrLeaseNotFound)
	}
}

func TestContainerUsesItsLease(t *testing.T) {
	c := testAgent(t)
	id := addContainer(t, c, false)

	_, release, err := c.container(id)
	if err != nil {
		t.Fatal(err)
	}
	if l := c.leases[c.containers[id].lease]; l.inUse != 1 {
		t.Errorf("inUse = %d while the container is used, want 1", l.inUse)
	}
	release()
	if l := c.leases[c.containers[id].lease]; l.inUse != 0 {
		t.Errorf("inUse = %d after release, want 0", l.inUse)
	}
}

func TestDeleteContainerRunning(t *testing.T) {
	c := testAgent(t)
	id := addContainer(t, c, true)
	err := c.DeleteContainer(context.Background(), id)
	if !errors.Is(err, ErrContainer) {
		t.Errorf("DeleteContainer() = %v, want %v", err, ErrContainer)
	}
	if got := crex.BlameOf(err); got != crex.BlameDeveloper {
		t.Errorf("blame = %q, want %q", got, crex.BlameDeveloper)
	}
	if _, _, err := c.container(id); err != nil {
		t.Errorf("container() after a refused deletion = %v, want nil", err)
	}
}

func TestDeleteContainerNotFound(t *testing.T) {
	c := testAgent(t)
	if err := c.DeleteContainer(context.Background(), "missing"); !errors.Is(err, agent.ErrContainerNotFound) {
		t.Errorf("DeleteContainer() = %v, want %v", err, agent.ErrContainerNotFound)
	}
}
