package containerd

import (
	"net/netip"
	"slices"
	"testing"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/manifest"
	"github.com/cruciblehq/crux/manifest/bundle"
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
	if api.boundPort.service != "api" || api.boundPort.name != "http" || api.port.Number != 80 || !slices.Equal(api.clients, []string{"web"}) {
		t.Errorf("first endpoint = %+v, want port http (80) of api, reached by web", api)
	}
	if db.boundPort.service != "db" || db.boundPort.name != "sql" || db.port.Number != 5432 || !slices.Equal(db.clients, []string{"api", "web"}) {
		t.Errorf("second endpoint = %+v, want port sql (5432) of db, reached by api and web", db)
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
