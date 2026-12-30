package containerd

import (
	"context"
	"log/slog"
	"net/netip"

	"github.com/cruciblehq/crux/agent/containerd/netns"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/xnetip"
)

// Length of the prefix each instance takes, a unique local /48 (RFC 4193).
const instancePrefixBits = 48

// Length of the subnet each running blueprint takes from the instance's prefix.
//
// Each container's address has 64 random bits after it, which makes it
// practically certain that no container gets an address another container
// of the instance had, so an address names one container.
const subnetBits = 64

// Number of subnets in the instance's prefix.
const subnetCount = 1 << (subnetBits - instancePrefixBits)

// Returns a random unique local /48 for the instance.
//
// No address or route in the namespace of links falls inside the returned
// prefix ([xnetip.ContainsAny] makes sure of that). Fails with [ErrBlueprint].
func newInstancePrefix(links *netns.Conn) (netip.Prefix, error) {
	taken, err := links.ListPrefixes()
	if err != nil {
		return netip.Prefix{}, crex.From(err).
			Is(ErrBlueprint).
			Description("failed to choose the instance's network prefix").
			Err()
	}
	p := xnetip.RandomUniqueLocal()
	for xnetip.ContainsAny(p, taken) {
		p = xnetip.RandomUniqueLocal()
	}
	return p, nil
}

// Returns a random /64 of prefix, an instance's prefix, that is not one of taken.
//
// Fails with [ErrBlueprint] when taken holds every /64 of prefix.
func newSubnet(prefix netip.Prefix, taken []netip.Prefix) (netip.Prefix, error) {
	used := make(map[netip.Prefix]bool, len(taken))
	for _, s := range taken {
		used[s] = true
	}
	if len(used) >= subnetCount {
		return netip.Prefix{}, crex.Fail(ErrBlueprint).
			Reason("every subnet of the instance's network is taken by another running blueprint").
			Recovery("Stop another blueprint on the instance, then try again.").
			Err()
	}
	s := xnetip.RandomPrefix(prefix, subnetBits)
	for used[s] {
		s = xnetip.RandomPrefix(prefix, subnetBits)
	}
	return s, nil
}

// Gives b a /64 of the instance's prefix that no other blueprint has, unless
// b has one. The caller must hold a.blueprintOps.
//
// b keeps its subnet until its workers are stopped, even when stopping them
// fails, so a container left behind never shares a subnet with another
// blueprint. Fails with [ErrBlueprint] when every subnet is taken.
func (a *Agent) takeSubnet(ctx context.Context, b *blueprint) error {
	if b.subnet.IsValid() {
		return nil
	}
	subnet, err := newSubnet(a.prefix, a.otherSubnets(b))
	if err != nil {
		return err
	}
	b.subnet = subnet
	slog.DebugContext(ctx, "subnet taken", "subnet", subnet)
	return nil
}

// Returns the subnets a blueprint must not take: the other blueprints' subnets,
// and the one set aside for endpoints' addresses.
func (a *Agent) otherSubnets(b *blueprint) []netip.Prefix {
	a.mu.Lock()
	defer a.mu.Unlock()
	taken := []netip.Prefix{a.endpointSubnet}
	for _, other := range a.blueprints {
		if other != b && other.subnet.IsValid() {
			taken = append(taken, other.subnet)
		}
	}
	return taken
}
