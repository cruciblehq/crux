package containerd

import (
	"context"
	"errors"
	"testing"

	"github.com/cruciblehq/crux/agent"
)

func TestImportContainerFilesNotFound(t *testing.T) {
	a := testAgent(t)
	if err := a.ImportContainerFiles(context.Background(), "missing", nil); !errors.Is(err, agent.ErrContainerNotFound) {
		t.Errorf("ImportContainerFiles() = %v, want %v", err, agent.ErrContainerNotFound)
	}
}
