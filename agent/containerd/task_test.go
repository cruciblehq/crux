package containerd

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/cruciblehq/crux/crex"
)

func TestNewRecordID(t *testing.T) {
	id := newRecordID()
	if !strings.HasSuffix(id, "-"+containerIDSuffix) {
		t.Errorf("newRecordID() = %q, want the suffix %q", id, containerIDSuffix)
	}
	if other := newRecordID(); other == id {
		t.Errorf("newRecordID() = %q twice, want a new ID each time", id)
	}
}

func TestContainerStartRunning(t *testing.T) {
	ctr := &container{
		id:   "c1",
		task: runningTask{},
	}
	err := ctr.start(context.Background(), newRecordID())
	if !errors.Is(err, ErrContainer) {
		t.Errorf("start() = %v, want %v", err, ErrContainer)
	}
	if got := crex.BlameOf(err); got != crex.BlameDeveloper {
		t.Errorf("blame = %q, want %q", got, crex.BlameDeveloper)
	}
}

func TestContainerStopNotRunning(t *testing.T) {
	err := (&container{id: "c1"}).stop(context.Background())
	if !errors.Is(err, ErrContainer) {
		t.Errorf("stop() = %v, want %v", err, ErrContainer)
	}
	if got := crex.BlameOf(err); got != crex.BlameDeveloper {
		t.Errorf("blame = %q, want %q", got, crex.BlameDeveloper)
	}
}
