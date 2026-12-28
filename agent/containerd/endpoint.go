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
)

// A port that other services connect to.
//
// When one service depends on another, its replicas never connect to the other
// service's containers directly. They connect to an endpoint: an address on
// this instance that stands for one port of the other service. The firewall
// sends each new connection to one of that service's replicas that is ready.
// The services that may connect are the endpoint's clients.
type endpoint struct {
	service string        // ID of the service that serves the port.
	port    manifest.Port // The port's number and protocol.
	addr    netip.Addr    // Address clients connect to.
	clients []string      // IDs of the services allowed to connect.
}

// What the firewall needs to know about one endpoint.
//
// It holds where clients connect, which containers may take the connections,
// and which containers may open them.
type endpointRule struct {
	addr    netip.Addr    // Address clients connect to.
	port    manifest.Port // Port clients connect to.
	members []netip.Addr  // Addresses of the replicas that are ready to take connections.
	clients []network     // Networks of the containers allowed to connect.
}

// The service and port name an endpoint is for.
type endpointKey struct {
	service string // The service's ID.
	port    string // The port's name.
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
	keys := slices.SortedFunc(maps.Keys(clients), func(x, y endpointKey) int {
		return cmp.Or(cmp.Compare(x.service, y.service), cmp.Compare(x.port, y.port))
	})
	ingress := make(map[string]manifest.Ingress, len(info.Services))
	for _, s := range info.Services {
		ingress[s.ID] = s.Ingress
	}
	endpoints := make([]*endpoint, 0, len(keys))
	for _, k := range keys {
		endpoints = append(endpoints, &endpoint{
			service: k.service,
			port:    ingress[k.service][k.port],
			addr:    randomAddr(subnet),
			clients: clients[k],
		})
	}
	return endpoints
}

// For every port that a binding asks for, finds the services allowed to
// connect to it.
//
// Bindings to services this instance does not run are left out. A service
// that binds to the same port twice is listed once.
func allEndpointClients(info agent.BlueprintInfo) map[endpointKey][]string {
	held := make(map[string]bool, len(info.Services))
	for _, s := range info.Services {
		held[s.ID] = true
	}
	clients := make(map[endpointKey][]string)
	for _, s := range info.Services {
		for _, b := range s.Bindings {
			if !held[b.Service] {
				continue
			}
			for _, port := range b.Ports {
				k := endpointKey{
					service: b.Service,
					port:    port,
				}
				if !slices.Contains(clients[k], s.ID) {
					clients[k] = append(clients[k], s.ID)
				}
			}
		}
	}
	return clients
}

// Rewrites the instance's firewall so that it matches the running blueprints'
// endpoints as they are now.
//
// Only one update runs at a time. Each one reads the current state when it
// starts, so after a burst of changes the last update leaves the firewall
// right. The records of what the firewall allows carry ctx's log attributes,
// which name what caused the update. Fails with [ErrBlueprint].
func (a *Agent) updateFirewall(ctx context.Context) error {
	a.firewallMu.Lock()
	defer a.firewallMu.Unlock()
	rules := a.firewallRules()
	if err := writeFirewall(rules); err != nil {
		return err
	}
	for _, r := range rules {
		links := make([]string, 0, len(r.clients))
		for _, n := range r.clients {
			links = append(links, n.link)
		}
		slog.DebugContext(ctx, "firewall allows connections to an endpoint",
			"address", r.addr,
			"port", r.port.Number,
			"protocol", r.port.Protocol,
			"members", r.members,
			"client_links", links,
		)
	}
	return nil
}

// Updates the instance's firewall after the state of a blueprint's workers
// changed, and logs a failure.
//
// As the state of workers and containers changes, so changes which replicas
// take an endpoint's connections, and which containers may open them. These
// changes happen in the background, in a worker's supervisor or when a worker
// reports, so there is no request to return a failure to.
func (a *Agent) updateFirewallAfterChange(ctx context.Context) {
	if err := a.updateFirewall(ctx); err != nil {
		logFailure(ctx, "cannot update the instance's firewall", "", err)
	}
}

// Collects what the firewall needs for every endpoint of the running blueprints.
func (a *Agent) firewallRules() []endpointRule {
	a.mu.Lock()
	running := make([]*blueprint, 0, len(a.blueprints))
	for _, b := range a.blueprints {
		if len(b.endpoints) > 0 {
			running = append(running, b)
		}
	}
	a.mu.Unlock()
	var rules []endpointRule
	for _, b := range running {
		for _, e := range b.endpoints {
			rules = append(rules, b.endpointRule(e))
		}
	}
	return rules
}

// Works out who may connect to an endpoint, and who can take the connections.
//
// Every container of a client service may connect. Every replica of the
// endpoint's service that is ready can take connections.
func (b *blueprint) endpointRule(e *endpoint) endpointRule {
	rule := endpointRule{
		addr: e.addr,
		port: e.port,
	}
	for _, rp := range b.replicas {
		if rp.desc.Service == e.service {
			if addr, ok := rp.readyAddr(); ok {
				rule.members = append(rule.members, addr)
			}
		}
		if slices.Contains(e.clients, rp.desc.Service) {
			rule.clients = append(rule.clients, rp.allNetworks()...)
		}
	}
	return rule
}

// Returns the address connections to the replica should go to, and whether
// the replica is ready for them.
//
// A replica is ready when the current container of each of its workers has
// reported that it can serve. A replica of a service with ports has a single
// worker, which serves them, so its address is that worker's.
func (rp *replica) readyAddr() (netip.Addr, bool) {
	var addr netip.Addr
	for _, w := range rp.workers {
		n, ready := w.currentNetwork()
		if !ready || len(n.addrs) == 0 {
			return netip.Addr{}, false
		}
		addr = n.addrs[0]
	}
	return addr, addr.IsValid()
}

// Returns the networks of the containers the replica's workers run in now.
func (rp *replica) allNetworks() []network {
	var networks []network
	for _, w := range rp.workers {
		if n, _ := w.currentNetwork(); n.link != "" {
			networks = append(networks, n)
		}
	}
	return networks
}
