package containerd

import (
	"context"
	"testing"
)

func TestDiscardWorkerWithoutContainer(t *testing.T) {
	c := testAgent(t)
	w := &station{running: true}
	if err := c.discardWorker(context.Background(), w); err != nil {
		t.Errorf("discardWorker() = %v, want nil", err)
	}
}
