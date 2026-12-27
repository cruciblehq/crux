package containerd

import (
	"crypto/rand"
	"errors"
	"fmt"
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
// firewall drops every packet on the link ([resetFirewall]), so the container
// reaches nothing.
type network struct {
	netns string       // Path of the network namespace.
	link  string       // Name of the instance's end of the pair.
	addrs []netip.Addr // The container's addresses, one for each address family it has.
}

// Prepares the instance for its containers' networks.
//
// Resets the instance's firewall to the baseline ([resetFirewall]) and the
// directory of namespaces in runtimeDir, connects to the instance's routing
// netlink, and chooses the instance's prefix ([newInstancePrefix]). Returns
// the directory, the connection, and the prefix. Fails with [ErrBlueprint].
func openNetworking(runtimeDir string) (string, *netns.Conn, netip.Prefix, error) {
	if err := resetFirewall(); err != nil {
		return "", nil, netip.Prefix{}, err
	}
	netnsDir := filepath.Join(runtimeDir, netnsDirName)
	if err := netns.ResetDir(netnsDir); err != nil {
		return "", nil, netip.Prefix{}, crex.Wrap(ErrBlueprint, err)
	}
	links, err := netns.DialCurrent()
	if err != nil {
		return "", nil, netip.Prefix{}, crex.Wrap(ErrBlueprint, err)
	}
	prefix, err := newInstancePrefix(links)
	if err != nil {
		_ = links.Close()
		return "", nil, netip.Prefix{}, err
	}
	return netnsDir, links, prefix, nil
}

// Creates a container's network, with an address in subnet and nothing allowed.
//
// The network namespace gets a random name, so no container ever finds another's,
// and a veth pair joins it to the instance. Nothing is left when creating fails.
func (a *Agent) createNetwork(subnet netip.Prefix) (network, error) {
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

// Prepares the instance's end and the container's end of n's link, each with
// a permanent neighbor entry for the other end.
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

// Brings the instance's end of n's link up, gives it [gatewayAddr], and routes
// each of n's addresses to it, at containerMAC, the container's end.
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

// Brings the container's end of n's link up through c, gives it n's addresses,
// and routes everything through the instance's end, at instanceMAC.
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
func (a *Agent) removeNetwork(n network) error {
	return errors.Join(
		a.links.DeleteLink(n.link),
		netns.Remove(n.netns),
	)
}

// Returns a random name for a link the agent adds to the instance.
//
// The name has 55 random bits, so no two links of the instance get the same.
func randomLinkName() string {
	random := strings.ToLower(rand.Text())
	return fmt.Sprintf("%s%s", linkNamePrefix, random[:maxLinkNameLen-len(linkNamePrefix)])
}
