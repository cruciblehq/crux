package containerd

import (
	"errors"
	"testing"

	"github.com/containerd/errdefs"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/crex"
)

func TestTagUnavailable(t *testing.T) {
	var err error = errdefs.ErrUnavailable
	tagUnavailable(&err)
	if !errors.Is(err, agent.ErrUnavailable) {
		t.Errorf("tagUnavailable() = %v, want %v", err, agent.ErrUnavailable)
	}
	if !crex.IsTransient(err) {
		t.Error("transient = false, want true")
	}
}

func TestTagUnavailableOtherError(t *testing.T) {
	var err error = errdefs.ErrNotFound
	tagUnavailable(&err)
	if errors.Is(err, agent.ErrUnavailable) {
		t.Errorf("tagUnavailable() = %v, want it untagged", err)
	}
}

func TestTagUnavailableNil(t *testing.T) {
	var err error
	tagUnavailable(&err)
	if err != nil {
		t.Errorf("tagUnavailable() = %v, want nil", err)
	}
}

func TestDescribe(t *testing.T) {
	err := crex.Newf(ErrContainer, "the container has no task")
	describe(&err, "failed to stop a container")
	if got := crex.Description(err); got != "failed to stop a container" {
		t.Errorf("description = %q, want %q", got, "failed to stop a container")
	}
	if !errors.Is(err, ErrContainer) {
		t.Errorf("describe() = %v, want %v", err, ErrContainer)
	}
}

func TestDescribeNil(t *testing.T) {
	var err error
	describe(&err, "failed to stop a container")
	if err != nil {
		t.Errorf("describe() = %v, want nil", err)
	}
}
