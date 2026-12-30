package containerd

import (
	"errors"
	"testing"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest/bundle"
)

func testPlacement() placement {
	return placement{
		b:  &blueprint{namespace: "crux.acme.shop.1.2.3"},
		rp: &replica{desc: bundle.Replica{ID: "api-1", Service: "api"}},
		w: &station{
			desc:   bundle.Worker{Name: "main"},
			cgroup: "/crux.acme.shop.1.2.3/s1/api-1/main",
		},
	}
}

func TestPlacementAt(t *testing.T) {
	err := testPlacement().at(crex.Newf(ErrContainer, "the image has no command"))
	if !errors.Is(err, ErrContainer) {
		t.Errorf("at() = %v, want %v", err, ErrContainer)
	}
	if got, want := crex.Reason(err), `the image has no command (at replica "api-1" > worker "main")`; got != want {
		t.Errorf("reason = %q, want %q", got, want)
	}
}

func TestPlacementCheckWorker(t *testing.T) {
	if err := testPlacement().checkWorker(); err != nil {
		t.Errorf("checkWorker() = %v, want nil", err)
	}
}

func TestPlacementCheckWorkerWithoutWorker(t *testing.T) {
	err := placement{}.checkWorker()
	if !errors.Is(err, bundle.ErrInvalidProfile) {
		t.Errorf("checkWorker() = %v, want %v", err, bundle.ErrInvalidProfile)
	}
	if _, ok := crex.PublicReason(err); !ok {
		t.Error("public = false, want true")
	}
}

func TestPlacementHome(t *testing.T) {
	namespace, cgroupParent := testPlacement().home(DefaultNamespace)
	if namespace != "crux.acme.shop.1.2.3" || cgroupParent != "/crux.acme.shop.1.2.3/s1/api-1/main" {
		t.Errorf("home() = %q, %q, want the blueprint's namespace and the worker's cgroup", namespace, cgroupParent)
	}
}

func TestPlacementHomeWithoutWorker(t *testing.T) {
	namespace, cgroupParent := placement{}.home(DefaultNamespace)
	if namespace != DefaultNamespace || cgroupParent != namespaceCgroup(DefaultNamespace) {
		t.Errorf("home() = %q, %q, want the agent's namespace and its cgroup", namespace, cgroupParent)
	}
}
