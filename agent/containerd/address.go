package containerd

import (
	"crypto/rand"
	"net/netip"
	"slices"

	"github.com/cruciblehq/crux/agent/containerd/netns"
	"github.com/cruciblehq/crux/crex"
)

// Length of the prefix each instance takes, a unique local /48 (RFC 4193).
const instancePrefixBits = 48

// Length of the subnet each running blueprint takes from the instance's prefix.
const subnetBits = 64

// Number of subnets in the instance's prefix.
const subnetCount = 1 << (subnetBits - instancePrefixBits)

// First byte of every unique local address (ULA) with a random global ID.
const uniqueLocalByte = 0xfd

// Returns a random unique local /48 for the instance.
//
// No address or route in the namespace of links falls inside the returned
// prefix ([holdsAny] makes sure of that). Fails with [ErrBlueprint].
func newInstancePrefix(links *netns.Conn) (netip.Prefix, error) {
	taken, err := links.ListPrefixes()
	if err != nil {
		return netip.Prefix{}, crex.From(err).
			Is(ErrBlueprint).
			Description("cannot choose the instance's network prefix").
			Err()
	}
	p := randomInstancePrefix()
	for holdsAny(p, taken) {
		p = randomInstancePrefix()
	}
	return p, nil
}

// Returns a unique local /48 with a random global ID.
func randomInstancePrefix() netip.Prefix {
	var b [16]byte
	b[0] = uniqueLocalByte
	rand.Read(b[1 : instancePrefixBits/8])
	return netip.PrefixFrom(netip.AddrFrom16(b), instancePrefixBits)
}

// Whether p holds one of taken, as long as p or longer.
//
// A shorter prefix that holds p, such as a default route, takes nothing from
// p. Routes to p's addresses are longer, so they win.
func holdsAny(p netip.Prefix, taken []netip.Prefix) bool {
	return slices.ContainsFunc(taken, func(t netip.Prefix) bool {
		return t.Bits() >= p.Bits() && p.Contains(t.Addr())
	})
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
	s := randomSubnet(prefix)
	for used[s] {
		s = randomSubnet(prefix)
	}
	return s, nil
}

// Returns a random /64 of prefix, an instance's prefix.
func randomSubnet(prefix netip.Prefix) netip.Prefix {
	b := prefix.Addr().As16()
	rand.Read(b[instancePrefixBits/8 : subnetBits/8])
	return netip.PrefixFrom(netip.AddrFrom16(b), subnetBits)
}

// Returns an address of subnet, a /64, with a random interface ID.
//
// 64 random bits make it practically certain that no container gets an address
// another container of the instance had, so an address names one container.
func randomAddr(subnet netip.Prefix) netip.Addr {
	b := subnet.Addr().As16()
	rand.Read(b[subnetBits/8:])
	return netip.AddrFrom16(b)
}
