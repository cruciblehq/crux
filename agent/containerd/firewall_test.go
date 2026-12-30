package containerd

import (
	"fmt"
	"net/netip"
	"slices"
	"testing"

	"github.com/cruciblehq/crux/companion"
	"github.com/cruciblehq/crux/manifest/bundle"
)

func testReplica(service string, n network, ready bool) *replica {
	w := &station{network: n}
	if ready {
		w.readiness = companion.WorkerReadinessReady
	}
	return &replica{
		desc:     bundle.Replica{ID: fmt.Sprintf("%s-1", service), Service: service},
		stations: []*station{w},
	}
}

func TestFirewallEndpoint(t *testing.T) {
	memberNet := network{link: "cruxmember", addrs: []netip.Addr{netip.MustParseAddr("fd12:3456:789a:1::2")}}
	clientNet := network{link: "cruxclient", addrs: []netip.Addr{netip.MustParseAddr("fd12:3456:789a:1::3")}}
	b := &blueprint{
		replicas: []*replica{
			testReplica("db", memberNet, true),
			testReplica("api", clientNet, false),
			testReplica("cache", network{link: "cruxother"}, true),
		},
	}
	e := &endpoint{
		boundPort: boundPort{service: "db", name: "sql"},
		addr:      netip.MustParseAddr("fd12:3456:789a:ffff::1"),
		clients:   []string{"api"},
	}
	fe := b.firewallEndpoint(e)
	if !slices.Equal(fe.Members, memberNet.addrs) {
		t.Errorf("members = %v, want %v", fe.Members, memberNet.addrs)
	}
	if len(fe.Clients) != 1 || fe.Clients[0].Link != clientNet.link {
		t.Errorf("clients = %+v, want the network of api", fe.Clients)
	}
}

func TestFirewallEndpointSkipsMemberNotReady(t *testing.T) {
	n := network{link: "cruxmember", addrs: []netip.Addr{netip.MustParseAddr("fd12:3456:789a:1::2")}}
	b := &blueprint{
		replicas: []*replica{testReplica("db", n, false)},
	}
	if fe := b.firewallEndpoint(&endpoint{boundPort: boundPort{service: "db", name: "sql"}}); len(fe.Members) != 0 {
		t.Errorf("members = %v, want none", fe.Members)
	}
}
