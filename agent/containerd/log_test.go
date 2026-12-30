package containerd

import (
	"errors"
	"testing"

	"github.com/cruciblehq/crux/crex"
)

func TestBackgroundFailure(t *testing.T) {
	err := backgroundFailure("failed to delete a lease its client ended", "Check that containerd is running.", crex.Newf(ErrContainer, "container %q is stuck", "c1"))

	if !errors.Is(err, ErrContainer) {
		t.Errorf("error = %v, want %v", err, ErrContainer)
	}
	if got := crex.Description(err); got != "failed to delete a lease its client ended" {
		t.Errorf("description = %q, want the step that failed", got)
	}
	if got := crex.Reason(err); got != `container "c1" is stuck` {
		t.Errorf("reason = %q, want the failure's reason", got)
	}
	if got := crex.Recovery(err); got != "Check that containerd is running." {
		t.Errorf("recovery = %q, want the given recovery", got)
	}
}

func TestBackgroundFailureKeepsRecovery(t *testing.T) {
	cause := crex.Fail(ErrContainer).
		Reason("the container is stuck").
		Recovery("Restart the instance.").
		Err()
	if got := crex.Recovery(backgroundFailure("failed to delete a container", "", cause)); got != "Restart the instance." {
		t.Errorf("recovery = %q, want the cause's recovery", got)
	}
}
