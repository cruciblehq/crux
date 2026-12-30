//go:build linux

package containerd

import (
	"context"
	"testing"
)

func TestRestoreStartsRunningBlueprint(t *testing.T) {
	cfg := testAgentConfig(t)
	a := openTestAgent(t, cfg)
	startTestBlueprint(t, a)
	if err := a.Close(); err != nil {
		t.Fatalf("Close() = %v", err)
	}
	restored := openTestAgent(t, cfg)
	if err := restored.Restore(context.Background()); err != nil {
		t.Fatalf("Restore() = %v", err)
	}
	checkWorkerRunning(t, restored, true)
}

func TestRestoreKeepsStoppedBlueprint(t *testing.T) {
	cfg := testAgentConfig(t)
	a := openTestAgent(t, cfg)
	ctx := context.Background()
	if err := a.CreateBlueprint(ctx, testWorkerBlueprintID, testWorkerBlueprint(t, a)); err != nil {
		t.Fatalf("CreateBlueprint() = %v", err)
	}
	if err := a.Close(); err != nil {
		t.Fatalf("Close() = %v", err)
	}
	restored := openTestAgent(t, cfg)
	if err := restored.Restore(ctx); err != nil {
		t.Fatalf("Restore() = %v", err)
	}
	checkWorkerRunning(t, restored, false)
}
