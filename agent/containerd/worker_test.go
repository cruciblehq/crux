package containerd

import (
	"context"
	"testing"

	workerprotocol "github.com/cruciblehq/crux/worker"
	"github.com/cruciblehq/crux/worker/control"
)

const testContainerCgroup = "/crux.acme.shop.1.0.0/web/api-1/main/c1"

func report(cg string, state workerprotocol.ReadinessState) control.Report {
	r := control.Report{Cgroup: cg}
	r.Readiness.State = state
	return r
}

func TestDiscardWorkerWithoutContainer(t *testing.T) {
	c := testAgent(t)
	w := &worker{running: true}
	if err := c.discardWorker(context.Background(), w); err != nil {
		t.Errorf("discardWorker() = %v, want nil", err)
	}
}

func TestApplyReport(t *testing.T) {
	w := &worker{}
	w.setContainerCgroup(testContainerCgroup)
	state, changed := w.applyReport(report(testContainerCgroup, workerprotocol.ReadinessReady))
	if state != workerprotocol.ReadinessReady || !changed {
		t.Errorf("applyReport() = %q, %t, want %q, true", state, changed, workerprotocol.ReadinessReady)
	}
	state, changed = w.applyReport(report(testContainerCgroup, workerprotocol.ReadinessReady))
	if state != workerprotocol.ReadinessReady || changed {
		t.Errorf("applyReport() again = %q, %t, want %q, false", state, changed, workerprotocol.ReadinessReady)
	}
	state, changed = w.applyReport(report(testContainerCgroup, workerprotocol.ReadinessUnavailable))
	if state != workerprotocol.ReadinessUnavailable || !changed {
		t.Errorf("applyReport() unavailable = %q, %t, want %q, true", state, changed, workerprotocol.ReadinessUnavailable)
	}
	if _, ready := w.currentNetwork(); ready {
		t.Error("ready = true while unavailable, want false")
	}
}

func TestApplyReportFromOtherContainer(t *testing.T) {
	w := &worker{}
	w.setContainerCgroup(testContainerCgroup)
	if state, changed := w.applyReport(report("/crux.acme.shop.1.0.0/web/api-1/main/c0", workerprotocol.ReadinessReady)); state != workerprotocol.ReadinessStarting || changed {
		t.Errorf("applyReport() = %q, %t, want starting, false", state, changed)
	}
}

func TestApplyReportWithoutContainer(t *testing.T) {
	w := &worker{}
	if state, changed := w.applyReport(report(testContainerCgroup, workerprotocol.ReadinessReady)); state != workerprotocol.ReadinessStarting || changed {
		t.Errorf("applyReport() = %q, %t, want starting, false", state, changed)
	}
}

func TestSetContainerCgroupResetsReadiness(t *testing.T) {
	w := &worker{}
	w.setContainerCgroup(testContainerCgroup)
	w.applyReport(report(testContainerCgroup, workerprotocol.ReadinessReady))
	w.setContainerCgroup("/crux.acme.shop.1.0.0/web/api-1/main/c2")
	if w.readiness != workerprotocol.ReadinessStarting {
		t.Errorf("readiness = %q after a new container, want starting", w.readiness)
	}
}
