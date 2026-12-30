//go:build linux

package containerd

import (
	"context"
	"fmt"
	"syscall"
	"testing"
	"time"

	"github.com/containerd/containerd/v2/pkg/namespaces"
)

// Longest wait for a supervisor to start a worker again. The first restart is
// immediate, so this only bounds a test that would otherwise hang.
const restartTimeout = 30 * time.Second

func TestSupervisionStartsWorkerAgain(t *testing.T) {
	a := testOpenAgent(t)
	startTestBlueprint(t, a)
	b, w := testStation(t, a)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	filter := fmt.Sprintf("topic==%q,namespace==%q", "/tasks/start", b.namespace)
	started, errs := a.conn.Subscribe(ctx, filter)
	if err := w.ctr.task.Kill(namespaces.WithNamespace(ctx, b.namespace), syscall.SIGKILL); err != nil {
		t.Fatalf("Kill() = %v", err)
	}
	timer := time.NewTimer(restartTimeout)
	defer timer.Stop()
	select {
	case <-started:
	case err := <-errs:
		t.Fatalf("Subscribe() = %v", err)
	case <-timer.C:
		t.Fatal("the worker was not started again after its container exited")
	}
}
