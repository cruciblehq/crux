package containerd

import (
	"context"
	"testing"

	"github.com/cruciblehq/crux/agent"
)

func TestUpdateContainerImageConfig(t *testing.T) {
	c := testAgent(t)
	id := addContainer(t, c, false)
	cfg := agent.ImageConfig{
		Cmd: []string{"serve"},
	}
	if err := c.UpdateContainerImageConfig(context.Background(), id, cfg); err != nil {
		t.Fatalf("UpdateContainerImageConfig() = %v", err)
	}
	got, err := c.ReadContainerImageConfig(context.Background(), id)
	if err != nil {
		t.Fatalf("ReadContainerImageConfig() = %v", err)
	}
	if len(got.Cmd) != 1 || got.Cmd[0] != "serve" {
		t.Errorf("Cmd = %v, want %v", got.Cmd, cfg.Cmd)
	}
}
