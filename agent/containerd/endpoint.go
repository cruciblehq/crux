package containerd

import (
	"cmp"
	"context"
	"log/slog"
	"maps"
	"net/netip"
	"slices"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/manifest"
	"github.com/cruciblehq/crux/xnetip"
)

// A port that other services connect to.
//
// When one service depends on another, its replicas never connect to the other
// service's containers directly. They connect to an endpoint: an address on
// this instance that stands for one port of the other service. The firewall
// sends each new connection to one of that service's replicas that is ready.
// The services that may connect are the endpoint's clients.
type endpoint struct {
	boundPort boundPort     // Which port of which service the endpoint stands for.
	port      manifest.Port // The port's number and protocol.
	addr      netip.Addr    // Address clients connect to.
	clients   []string      // IDs of the services allowed to connect.
}

// A port that a binding in the blueprint asks for.
type boundPort struct {
	service string // ID of the service that serves the port.
	name    string // The port's name in that service's ingress.
}

// Creates an endpoint for every port that a binding in the blueprint asks for,
// each with a random address in subnet.
//
// A binding to a service that this instance does not run gets no endpoint,
// since the blueprint's description only holds the services that run here.
// The endpoints are sorted by service and then by port, so the order is
// always the same.
func newEndpointPerBoundPort(info agent.BlueprintInfo, subnet netip.Prefix) []*endpoint {
	clients := allEndpointClients(info)
	bound := slices.SortedFunc(maps.Keys(clients), func(x, y boundPort) int {
		return cmp.Or(cmp.Compare(x.service, y.service), cmp.Compare(x.name, y.name))
	})
	ingress := make(map[string]manifest.Ingress, len(info.Services))
	for _, s := range info.Services {
		ingress[s.ID] = s.Ingress
	}
	endpoints := make([]*endpoint, 0, len(bound))
	for _, bp := range bound {
		endpoints = append(endpoints, &endpoint{
			boundPort: bp,
			port:      ingress[bp.service][bp.name],
			addr:      xnetip.RandomAddr(subnet),
			clients:   clients[bp],
		})
	}
	return endpoints
}

// Sets the blueprint's endpoints, which its replicas may connect to. They are
// set when the blueprint starts, and cleared when its workers stop.
func (a *Agent) setEndpoints(ctx context.Context, b *blueprint, endpoints []*endpoint) {
	a.mu.Lock()
	b.endpoints = endpoints
	a.mu.Unlock()
	for _, e := range endpoints {
		slog.DebugContext(ctx, "endpoint set",
			"service", e.boundPort.service,
			"port", e.port.Number,
			"protocol", e.port.Protocol,
			"address", e.addr,
			"clients", e.clients,
		)
	}
}

// For every port that a binding asks for, finds the services allowed to
// connect to it.
//
// Bindings to services this instance does not run are left out. A service
// that binds to the same port twice is listed once.
func allEndpointClients(info agent.BlueprintInfo) map[boundPort][]string {
	held := make(map[string]bool, len(info.Services))
	for _, s := range info.Services {
		held[s.ID] = true
	}
	clients := make(map[boundPort][]string)
	for _, s := range info.Services {
		for _, b := range s.Bindings {
			if !held[b.Service] {
				continue
			}
			for _, port := range b.Ports {
				bp := boundPort{
					service: b.Service,
					name:    port,
				}
				if !slices.Contains(clients[bp], s.ID) {
					clients[bp] = append(clients[bp], s.ID)
				}
			}
		}
	}
	return clients
}

// Returns the address of each of the blueprint's endpoints, by the service
// and port it is for.
func (a *Agent) endpointAddrs(b *blueprint) map[boundPort]netip.Addr {
	a.mu.Lock()
	defer a.mu.Unlock()
	addrs := make(map[boundPort]netip.Addr, len(b.endpoints))
	for _, e := range b.endpoints {
		addrs[e.boundPort] = e.addr
	}
	return addrs
}
