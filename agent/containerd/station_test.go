package containerd

import (
	"testing"

	"github.com/cruciblehq/crux/companion"
	"github.com/cruciblehq/crux/companion/control"
)

const testContainerCgroup = "/crux.acme.shop.1.0.0/web/api-1/main/c1"

func report(cg string, state companion.WorkerReadinessState) control.Report {
	r := control.Report{Cgroup: cg}
	r.Readiness.State = state
	return r
}

func TestApplyReport(t *testing.T) {
	w := &station{}
	w.setContainerCgroup(testContainerCgroup)
	state, changed := w.applyReport(report(testContainerCgroup, companion.WorkerReadinessReady))
	if state != companion.WorkerReadinessReady || !changed {
		t.Errorf("applyReport() = %q, %t, want %q, true", state, changed, companion.WorkerReadinessReady)
	}
	state, changed = w.applyReport(report(testContainerCgroup, companion.WorkerReadinessReady))
	if state != companion.WorkerReadinessReady || changed {
		t.Errorf("applyReport() again = %q, %t, want %q, false", state, changed, companion.WorkerReadinessReady)
	}
	state, changed = w.applyReport(report(testContainerCgroup, companion.WorkerReadinessUnavailable))
	if state != companion.WorkerReadinessUnavailable || !changed {
		t.Errorf("applyReport() unavailable = %q, %t, want %q, true", state, changed, companion.WorkerReadinessUnavailable)
	}
	if _, ready := w.currentNetwork(); ready {
		t.Error("ready = true while unavailable, want false")
	}
}

func TestApplyReportFromOtherContainer(t *testing.T) {
	w := &station{}
	w.setContainerCgroup(testContainerCgroup)
	if state, changed := w.applyReport(report("/crux.acme.shop.1.0.0/web/api-1/main/c0", companion.WorkerReadinessReady)); state != companion.WorkerReadinessStarting || changed {
		t.Errorf("applyReport() = %q, %t, want starting, false", state, changed)
	}
}

func TestApplyReportWithoutContainer(t *testing.T) {
	w := &station{}
	if state, changed := w.applyReport(report(testContainerCgroup, companion.WorkerReadinessReady)); state != companion.WorkerReadinessStarting || changed {
		t.Errorf("applyReport() = %q, %t, want starting, false", state, changed)
	}
}

func TestSetContainerCgroupResetsReadiness(t *testing.T) {
	w := &station{}
	w.setContainerCgroup(testContainerCgroup)
	w.applyReport(report(testContainerCgroup, companion.WorkerReadinessReady))
	w.setContainerCgroup("/crux.acme.shop.1.0.0/web/api-1/main/c2")
	if w.readiness != companion.WorkerReadinessStarting {
		t.Errorf("readiness = %q after a new container, want starting", w.readiness)
	}
}
