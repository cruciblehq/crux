package containerd

import (
	"context"
	"testing"

	"github.com/cruciblehq/crux/worker/control"
)

const testContainerCgroup = "/crux.acme.shop.1.0.0/web/api-1/main/c1"

func readyReport(cg string, ready bool) control.Report {
	r := control.Report{Cgroup: cg}
	r.Readiness.Ready = ready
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
	ready, changed := w.applyReport(readyReport(testContainerCgroup, true))
	if !ready || !changed {
		t.Errorf("applyReport() = %t, %t, want true, true", ready, changed)
	}
	ready, changed = w.applyReport(readyReport(testContainerCgroup, true))
	if !ready || changed {
		t.Errorf("applyReport() again = %t, %t, want true, false", ready, changed)
	}
	ready, changed = w.applyReport(readyReport(testContainerCgroup, false))
	if ready || !changed {
		t.Errorf("applyReport() not ready = %t, %t, want false, true", ready, changed)
	}
}

func TestApplyReportFromOtherContainer(t *testing.T) {
	w := &worker{}
	w.setContainerCgroup(testContainerCgroup)
	if ready, changed := w.applyReport(readyReport("/crux.acme.shop.1.0.0/web/api-1/main/c0", true)); ready || changed {
		t.Errorf("applyReport() = %t, %t, want false, false", ready, changed)
	}
}

func TestApplyReportWithoutContainer(t *testing.T) {
	w := &worker{}
	if ready, changed := w.applyReport(readyReport(testContainerCgroup, true)); ready || changed {
		t.Errorf("applyReport() = %t, %t, want false, false", ready, changed)
	}
}

func TestSetContainerCgroupResetsReadiness(t *testing.T) {
	w := &worker{}
	w.setContainerCgroup(testContainerCgroup)
	w.applyReport(readyReport(testContainerCgroup, true))
	w.setContainerCgroup("/crux.acme.shop.1.0.0/web/api-1/main/c2")
	if w.ready {
		t.Error("ready = true after a new container, want false")
	}
}
