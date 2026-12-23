package containerd

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/manifest/bundle"
	"github.com/cruciblehq/crux/retry"
)

func testAgent(t *testing.T) *Agent {
	t.Helper()
	strategy, err := retry.NewConstant(time.Second)
	if err != nil {
		t.Fatal(err)
	}
	restarts, err := retry.NewBackoff(strategy, restartReset)
	if err != nil {
		t.Fatal(err)
	}
	stateDir := t.TempDir()
	return &Agent{
		namespace:    DefaultNamespace,
		blueprintDir: filepath.Join(stateDir, blueprintDirName),
		restarts:     *restarts,
		leases:       make(map[agent.LeaseID]*lease),
		containers:   make(map[agent.ContainerID]*container),
		blueprints:   make(map[bundle.BlueprintID]*blueprint),
	}
}

func TestCheckOpen(t *testing.T) {
	c := testAgent(t)
	if err := c.checkOpen(); err != nil {
		t.Errorf("checkOpen() = %v, want nil", err)
	}
}

func TestCheckOpenClosed(t *testing.T) {
	c := testAgent(t)
	c.closed.Store(true)
	if err := c.checkOpen(); !errors.Is(err, agent.ErrClosed) {
		t.Errorf("checkOpen() = %v, want %v", err, agent.ErrClosed)
	}
}

func TestCloseClosed(t *testing.T) {
	c := testAgent(t)
	c.closed.Store(true)
	if err := c.Close(); err != nil {
		t.Errorf("Close() = %v, want nil", err)
	}
}

func TestHealthClosed(t *testing.T) {
	c := testAgent(t)
	c.closed.Store(true)
	if err := c.Health(context.Background()); !errors.Is(err, agent.ErrClosed) {
		t.Errorf("Health() = %v, want %v", err, agent.ErrClosed)
	}
}
