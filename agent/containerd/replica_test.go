package containerd

import (
	"net/netip"
	"testing"

	"github.com/cruciblehq/crux/companion"
	"github.com/cruciblehq/crux/manifest/bundle"
)

func readyStation(addr string) *station {
	return &station{
		network: network{
			link:  "veth-test",
			addrs: []netip.Addr{netip.MustParseAddr(addr)},
		},
		readiness: companion.WorkerReadinessReady,
	}
}

func TestNewReplica(t *testing.T) {
	c := testAgent(t)
	b := testBlueprint(t, c, nil)
	desc := bundle.Replica{
		ID:      "api-1",
		Service: "api",
		Env:     "prod",
		Workers: []bundle.Worker{{Name: "main"}, {Name: "helper"}},
	}
	rp := c.newReplica(b, "s1", desc)
	if rp.cgroup != "/crux.acme.shop.1.2.3/s1" {
		t.Errorf("cgroup = %q, want %q", rp.cgroup, "/crux.acme.shop.1.2.3/s1")
	}
	if len(rp.stations) != 2 {
		t.Fatalf("stations = %d, want 2", len(rp.stations))
	}
	if got, want := rp.stations[1].cgroup, "/crux.acme.shop.1.2.3/s1/api-1/helper"; got != want {
		t.Errorf("worker cgroup = %q, want %q", got, want)
	}
	if got := rp.stations[0].opts.Env["KEY"]; got != "value" {
		t.Errorf("environment variable KEY = %q, want %q", got, "value")
	}
	// Each worker counts its own restarts.
	if rp.stations[0].delays == rp.stations[1].delays {
		t.Error("the workers share their restart delays, want one backoff each")
	}
}

func TestReplicaReadyAddr(t *testing.T) {
	rp := &replica{stations: []*station{readyStation("fd12::1")}}
	addr, ready := rp.readyAddr()
	if !ready || addr != netip.MustParseAddr("fd12::1") {
		t.Errorf("readyAddr() = %v, %t, want fd12::1, true", addr, ready)
	}
}

func TestReplicaReadyAddrWorkerNotReady(t *testing.T) {
	rp := &replica{stations: []*station{readyStation("fd12::1"), {}}}
	if addr, ready := rp.readyAddr(); ready {
		t.Errorf("readyAddr() = %v, true, want not ready", addr)
	}
}

func TestReplicaReadyAddrWithoutWorkers(t *testing.T) {
	if addr, ready := (&replica{}).readyAddr(); ready {
		t.Errorf("readyAddr() = %v, true, want not ready", addr)
	}
}

func TestReplicaAllClients(t *testing.T) {
	rp := &replica{stations: []*station{readyStation("fd12::1"), {}}}
	clients := rp.allClients()
	if len(clients) != 1 || clients[0].Link != "veth-test" {
		t.Errorf("allClients() = %+v, want only the worker with a container", clients)
	}
}
