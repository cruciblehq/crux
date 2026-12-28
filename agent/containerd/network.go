package containerd

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"path/filepath"
	"strings"

	"github.com/cruciblehq/crux/agent/containerd/netns"
	"github.com/cruciblehq/crux/crex"
)

// The agent's runtime directory that holds each container's network namespace.
const netnsDirName = "netns"

// The link's name in each container's network namespace.
const containerLinkName = "eth0"

// How the name of every link the agent adds to the instance starts, as in
// crux3kq7vxm2pab. Random characters follow, up to [maxLinkNameLen].
const linkNamePrefix = "crux"

// Longest name the kernel gives a link.
const maxLinkNameLen = 15

// Address of the instance's end of every container's link, through which the
// container routes everything. It is link local, so each link has its own.
var gatewayAddr = netip.AddrFrom16([16]byte{0: 0xfe, 1: 0x80, 15: 1})

// Length of the prefix of link local addresses, fe80::/64.
const linkLocalBits = 64

// Prefix that holds every IPv6 address, the destination of a container's
// default route.
var everyIPv6Addr = netip.PrefixFrom(netip.IPv6Unspecified(), 0)

// A worker container's network.
//
// The container gets a network namespace of its own, joined to the instance by
// a veth pair. The container's end, [containerLinkName], holds the container's
// addresses, and routes everything to the instance's end at [gatewayAddr]. The
// instance routes each of the container's addresses to its end of the pair.
// Each end knows the other's link layer address from a permanent neighbor
// entry, so nothing on the link ever needs neighbor discovery. The instance's
// firewall drops everything on the link except the connections that bindings
// allow ([applyFirewall]), so a container can reach only the services its own
// service is bound to.
type network struct {
	netns string       // The network namespace's path.
	link  string       // Name of the instance's end of the pair.
	addrs []netip.Addr // The container's addresses, one for each address family it has.
}

// Prepares the instance for its containers' networks.
//
// The firewall goes back to the baseline first ([resetFirewall]), so no
// container can reach anything. Only then is IPv6 forwarding turned on, which
// containers need to reach each other through the instance, and which the
// firewall limits to what bindings allow. The directory of network namespaces
// in runtimeDir is reset, and the instance gets its network prefix
// ([newInstancePrefix]), with one /64 of it set aside for endpoints' addresses.
// Returns the directory, a connection to the instance's routing netlink, the
// prefix, and the /64 for endpoints. Fails with [ErrBlueprint].
func openNetworking(runtimeDir string) (string, *netns.Conn, netip.Prefix, netip.Prefix, error) {
	if err := resetFirewall(); err != nil {
		return "", nil, netip.Prefix{}, netip.Prefix{}, err
	}
	if err := netns.EnableForwarding(); err != nil {
		return "", nil, netip.Prefix{}, netip.Prefix{}, crex.Wrap(ErrBlueprint, err)
	}
	netnsDir := filepath.Join(runtimeDir, netnsDirName)
	if err := netns.ResetDir(netnsDir); err != nil {
		return "", nil, netip.Prefix{}, netip.Prefix{}, crex.Wrap(ErrBlueprint, err)
	}
	links, err := netns.DialCurrent()
	if err != nil {
		return "", nil, netip.Prefix{}, netip.Prefix{}, crex.Wrap(ErrBlueprint, err)
	}
	prefix, err := newInstancePrefix(links)
	if err != nil {
		_ = links.Close()
		return "", nil, netip.Prefix{}, netip.Prefix{}, err
	}
	return netnsDir, links, prefix, randomSubnet(prefix), nil
}

// Creates a container's network, with an address in subnet and nothing allowed.
//
// The network namespace gets a random name, so no container ever finds another's,
// and a veth pair joins it to the instance. Nothing is left when creating fails.
func (a *Agent) createNetwork(ctx context.Context, subnet netip.Prefix) (network, error) {
	n := network{
		netns: filepath.Join(a.netnsDir, rand.Text()),
		link:  randomLinkName(),
		addrs: []netip.Addr{randomAddr(subnet)},
	}
	if err := netns.Create(n.netns); err != nil {
		return network{}, err
	}
	if err := a.joinNetwork(n); err != nil {
		// A namespace left behind is removed when the agent next opens.
		_ = netns.Remove(n.netns)
		return network{}, err
	}
	slog.DebugContext(ctx, "network created",
		"namespace", n.netns,
		"link", n.link,
		"addresses", n.addrs,
	)
	return n, nil
}

// Joins n's network namespace to the instance with a veth pair, and prepares
// both ends.
//
// The pair is deleted when preparing fails.
func (a *Agent) joinNetwork(n network) error {
	if err := a.links.AddVeth(n.link, containerLinkName, n.netns); err != nil {
		return err
	}
	if err := a.prepareBothEnds(n); err != nil {
		// If this fails, the caller's removal of the namespace deletes the pair.
		_ = a.links.DeleteLink(n.link)
		return err
	}
	return nil
}

// Sets up both ends of a container's link. Each end gets a permanent neighbor
// entry for the other, so they never need to discover each other.
func (a *Agent) prepareBothEnds(n network) error {
	c, err := netns.Dial(n.netns)
	if err != nil {
		return err
	}
	defer c.Close()
	instanceMAC, err := a.links.HardwareAddr(n.link)
	if err != nil {
		return err
	}
	containerMAC, err := c.HardwareAddr(containerLinkName)
	if err != nil {
		return err
	}
	if err := a.prepareInstanceEnd(n, containerMAC); err != nil {
		return err
	}
	return n.prepareContainerEnd(c, instanceMAC)
}

// Sets up the instance's end of a container's link.
//
// The link comes up with [gatewayAddr], and the instance gets a route to each
// of the container's addresses through it. containerMAC, the container end's
// link layer address, goes into the neighbor entries for those addresses.
func (a *Agent) prepareInstanceEnd(n network, containerMAC net.HardwareAddr) error {
	if err := a.links.SetUp(n.link); err != nil {
		return err
	}
	if err := a.links.AddAddress(n.link, netip.PrefixFrom(gatewayAddr, linkLocalBits)); err != nil {
		return err
	}
	for _, addr := range n.addrs {
		if err := a.links.AddNeighbor(n.link, addr, containerMAC); err != nil {
			return err
		}
		if err := a.links.AddRoute(n.link, netip.PrefixFrom(addr, addr.BitLen()), netip.Addr{}); err != nil {
			return err
		}
	}
	return nil
}

// Sets up the container's end of its link, through a connection to the
// container's network namespace.
//
// The link comes up with the container's addresses, and a default route sends
// everything to the instance's end. instanceMAC, the instance end's link layer
// address, goes into the neighbor entry for [gatewayAddr].
func (n network) prepareContainerEnd(c *netns.Conn, instanceMAC net.HardwareAddr) error {
	if err := c.SetUp(containerLinkName); err != nil {
		return err
	}
	for _, addr := range n.addrs {
		if err := c.AddAddress(containerLinkName, netip.PrefixFrom(addr, addr.BitLen())); err != nil {
			return err
		}
	}
	if err := c.AddNeighbor(containerLinkName, gatewayAddr, instanceMAC); err != nil {
		return err
	}
	return c.AddRoute(containerLinkName, everyIPv6Addr, gatewayAddr)
}

// Deletes n's link, with its routes, and removes n's network namespace.
func (a *Agent) removeNetwork(ctx context.Context, n network) error {
	err := errors.Join(
		a.links.DeleteLink(n.link),
		netns.Remove(n.netns),
	)
	if err == nil {
		slog.DebugContext(ctx, "network removed", "link", n.link)
	}
	return err
}

// Returns a random name for a link the agent adds to the instance.
//
// The name has 55 random bits, so no two of the instance's links get the same.
func randomLinkName() string {
	random := strings.ToLower(rand.Text())
	return fmt.Sprintf("%s%s", linkNamePrefix, random[:maxLinkNameLen-len(linkNamePrefix)])
}
