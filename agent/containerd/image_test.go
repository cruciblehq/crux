package containerd

import (
	"context"
	"errors"
	"testing"

	"github.com/cruciblehq/crux/agent"
)

func TestImportImageLeaseNotFound(t *testing.T) {
	c := testAgent(t)
	if _, err := c.ImportImage(context.Background(), "missing", nil); !errors.Is(err, agent.ErrLeaseNotFound) {
		t.Errorf("ImportImage() = %v, want %v", err, agent.ErrLeaseNotFound)
	}
}
