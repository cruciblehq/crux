package containerd

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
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

// The agent works in a containerd namespace of its own, which the test deletes
// with everything in it, so tests never touch the instance's own agent.
func testContainerdAgent(t *testing.T) *Agent {
	t.Helper()
	if os.Geteuid() != 0 {
		t.Skip("containerd serves only root")
	}
	if _, err := os.Stat(DefaultContainerdSocket); err != nil {
		t.Skip("containerd is not running on this machine")
	}
	a := testAgent(t)
	a.namespace = fmt.Sprintf("crux-test-%s", strings.ToLower(rand.Text()))
	conn, archives, err := openAllStores(DefaultContainerdSocket, a.namespace, t.TempDir())
	if err != nil {
		t.Fatalf("openAllStores() = %v", err)
	}
	a.conn = conn
	a.cache = archives
	t.Cleanup(func() {
		if err := a.deleteBlueprintNamespace(context.Background(), a.namespace); err != nil {
			t.Errorf("deleteBlueprintNamespace() = %v", err)
		}
		_ = archives.Close()
		_ = conn.Close()
	})
	return a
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
