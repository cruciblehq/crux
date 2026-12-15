package containerd

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/cruciblehq/crux/agent"
)

func TestExecContainerNotStarted(t *testing.T) {
	c := testAgent(t)
	id := addContainer(t, c, false)
	var out bytes.Buffer
	if _, err := c.ExecContainer(context.Background(), id, &out, &out, "true", agent.ExecOptions{}); !errors.Is(err, agent.ErrContainerNotStarted) {
		t.Errorf("ExecContainer() = %v, want %v", err, agent.ErrContainerNotStarted)
	}
}
