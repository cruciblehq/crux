package containerd

import (
	"context"
	"log/slog"
	"slices"

	"github.com/cruciblehq/crux/agent/containerd/netns"
	"github.com/cruciblehq/crux/crex"
)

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
	endpoints := a.allowBoundConnections()
	if err := netns.WriteFirewall(endpoints); err != nil {
		return crex.Wrap(ErrBlueprint, err)
	}
	for _, e := range endpoints {
		links := make([]string, 0, len(e.Clients))
		for _, c := range e.Clients {
			links = append(links, c.Link)
		}
		slog.DebugContext(ctx, "firewall allows connections to an endpoint",
			"address", e.Addr,
			"port", e.Port.Number,
			"protocol", e.Port.Protocol,
			"members", e.Members,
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
		logFailure(ctx, "failed to update the instance's firewall", "", err)
	}
}

// Returns the endpoints of every running blueprint, with the clients that may
// connect to each and the members that take the connections.
//
// Only the containers that hold [Agent.boundConnections] take part, as clients
// or as members ([Agent.firewallNetwork]). The endpoints are the only
// connections the firewall lets through ([netns.WriteFirewall]).
func (a *Agent) allowBoundConnections() []netns.Endpoint {
	a.mu.Lock()
	running := make([]*blueprint, 0, len(a.blueprints))
	for _, b := range a.blueprints {
		if len(b.endpoints) > 0 {
			running = append(running, b)
		}
	}
	a.mu.Unlock()
	var endpoints []netns.Endpoint
	for _, b := range running {
		for _, e := range b.endpoints {
			endpoints = append(endpoints, b.firewallEndpoint(e))
		}
	}
	return endpoints
}

// Works out who may connect to an endpoint, and who can take the connections.
//
// Every container of a client service may connect. Every replica of the
// endpoint's service that is ready can take connections.
func (b *blueprint) firewallEndpoint(e *endpoint) netns.Endpoint {
	fe := netns.Endpoint{
		Addr: e.addr,
		Port: e.port,
	}
	for _, rp := range b.replicas {
		if rp.desc.Service == e.boundPort.service {
			if addr, ok := rp.readyAddr(); ok {
				fe.Members = append(fe.Members, addr)
			}
		}
		if slices.Contains(e.clients, rp.desc.Service) {
			fe.Clients = append(fe.Clients, rp.allClients()...)
		}
	}
	return fe
}

// Returns the container's network as the firewall sees it.
//
// A container that holds [Agent.boundConnections] is seen with its network.
// Any other container is seen with none, so it takes part in no rule.
func (a *Agent) firewallNetwork(ctr *container) network {
	if a.boundConnections.heldBy(ctr) {
		return ctr.network
	}
	return network{}
}
