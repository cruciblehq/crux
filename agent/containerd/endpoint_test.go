package containerd

import (
	"net/netip"
	"slices"
	"testing"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/manifest"
	"github.com/cruciblehq/crux/manifest/bundle"
	workerprotocol "github.com/cruciblehq/crux/worker"
)

var testEndpointSubnet = netip.MustParsePrefix("fd12:3456:789a:ffff::/64")

func endpointInfo() agent.BlueprintInfo {
	return agent.BlueprintInfo{
		Services: []bundle.Service{
			{ID: "api", Bindings: map[string]bundle.Binding{"db": {Service: "db", Ports: []string{"sql"}}}},
			{ID: "web", Bindings: map[string]bundle.Binding{"api": {Service: "api", Ports: []string{"http"}}, "db": {Service: "db", Ports: []string{"sql"}}}},
			{ID: "db", Ingress: manifest.Ingress{"sql": {Number: 5432, Protocol: manifest.ProtocolTCP}}},
		},
	}
}

func TestNewEndpointPerBoundPort(t *testing.T) {
	info := endpointInfo()
	info.Services[0].Ingress = manifest.Ingress{"http": {Number: 80, Protocol: manifest.ProtocolTCP}}
	endpoints := newEndpointPerBoundPort(info, testEndpointSubnet)
	if len(endpoints) != 2 {
		t.Fatalf("endpoints = %d, want 2", len(endpoints))
	}
	api, db := endpoints[0], endpoints[1]
	if api.service != "api" || api.port.Number != 80 || !slices.Equal(api.clients, []string{"web"}) {
		t.Errorf("first endpoint = %+v, want port 80 of api, reached by web", api)
	}
	if db.service != "db" || db.port.Number != 5432 || !slices.Equal(db.clients, []string{"api", "web"}) {
		t.Errorf("second endpoint = %+v, want port 5432 of db, reached by api and web", db)
	}
	for _, e := range endpoints {
		if !testEndpointSubnet.Contains(e.addr) {
			t.Errorf("address = %v, want one of %v", e.addr, testEndpointSubnet)
		}
	}
	if api.addr == db.addr {
		t.Errorf("both endpoints have address %v, want one each", api.addr)
	}
}

func TestNewEndpointPerBoundPortSkipsServiceOnOtherCompute(t *testing.T) {
	info := endpointInfo()
	info.Services = info.Services[:1]
	endpoints := newEndpointPerBoundPort(info, testEndpointSubnet)
	if len(endpoints) != 0 {
		t.Errorf("endpoints = %d, want 0, since db is not on the compute", len(endpoints))
	}
}

func testReplica(service string, n network, ready bool) *replica {
	w := &worker{network: n}
	if ready {
		w.readiness = workerprotocol.ReadinessReady
	}
	return &replica{
		desc:    bundle.Replica{ID: service + "-1", Service: service},
		workers: []*worker{w},
	}
}

func TestEndpointRule(t *testing.T) {
	memberNet := network{link: "cruxmember", addrs: []netip.Addr{netip.MustParseAddr("fd12:3456:789a:1::2")}}
	clientNet := network{link: "cruxclient", addrs: []netip.Addr{netip.MustParseAddr("fd12:3456:789a:1::3")}}
	b := &blueprint{
		replicas: []*replica{
			testReplica("db", memberNet, true),
			testReplica("api", clientNet, false),
			testReplica("cache", network{link: "cruxother"}, true),
		},
	}
	e := &endpoint{service: "db", addr: netip.MustParseAddr("fd12:3456:789a:ffff::1"), clients: []string{"api"}}
	rule := b.endpointRule(e)
	if !slices.Equal(rule.members, memberNet.addrs) {
		t.Errorf("members = %v, want %v", rule.members, memberNet.addrs)
	}
	if len(rule.clients) != 1 || rule.clients[0].link != clientNet.link {
		t.Errorf("clients = %+v, want the network of api", rule.clients)
	}
}

func TestEndpointRuleSkipsMemberNotReady(t *testing.T) {
	n := network{link: "cruxmember", addrs: []netip.Addr{netip.MustParseAddr("fd12:3456:789a:1::2")}}
	b := &blueprint{
		replicas: []*replica{testReplica("db", n, false)},
	}
	if rule := b.endpointRule(&endpoint{service: "db"}); len(rule.members) != 0 {
		t.Errorf("members = %v, want none", rule.members)
	}
}
