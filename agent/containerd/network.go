package containerd

import (
	"crypto/rand"
	"errors"
	"fmt"
	"net/netip"
	"path/filepath"
	"strings"

	"github.com/cruciblehq/crux/agent/containerd/netns"
	"github.com/cruciblehq/crux/crex"
)

// The agent's runtime directory that holds each container's network namespace.
const netnsDirName = "netns"

// Setting of a container's network namespace, given as a path below /proc/sys,
// and the value written to it.
const (
	defaultAcceptDAD = "net/ipv6/conf/default/accept_dad" // Whether a new link checks that no other host on it has its addresses.
	noDAD            = "0"                                // Value of [defaultAcceptDAD] that skips the check.
)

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
// The container gets a network namespace of its own, joined to the instance
// by a veth pair. The container's end of the pair, [containerLinkName], holds
// the container's addresses, and routes everything to the instance's end at
// [gatewayAddr]. The instance routes each of the container's addresses to
// its end of the pair. The container reaches nothing else but the instance's
// own addresses.
type network struct {
	netns string       // Path of the network namespace.
	link  string       // Name of the instance's end of the pair.
	addrs []netip.Addr // The container's addresses, one for each address family it has.
}

// Prepares the instance for its containers' networks.
//
// Resets the directory of namespaces in runtimeDir, connects to the instance's
// routing netlink, and chooses the instance's prefix ([newInstancePrefix]).
// Returns the directory, the connection, and the prefix. Fails with [ErrBlueprint].
func openNetworking(runtimeDir string) (string, *netns.Conn, netip.Prefix, error) {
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
	if err := createNetns(n.netns); err != nil {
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
	err := a.prepareInstanceEnd(n)
	if err == nil {
		err = n.prepareContainerEnd()
	}
	if err != nil {
		// If this fails, the caller's removal of the namespace deletes the pair.
		_ = a.links.DeleteLink(n.link)
		return err
	}
	return nil
}

// Brings the instance's end of n's link up, gives it [gatewayAddr], and
// routes each of n's addresses to it.
func (a *Agent) prepareInstanceEnd(n network) error {
	if err := a.links.SetUp(n.link); err != nil {
		return err
	}
	if err := a.links.AddAddress(n.link, netip.PrefixFrom(gatewayAddr, linkLocalBits)); err != nil {
		return err
	}
	for _, addr := range n.addrs {
		if err := a.links.AddRoute(n.link, netip.PrefixFrom(addr, addr.BitLen()), netip.Addr{}); err != nil {
			return err
		}
	}
	return nil
}

// Brings the container's end of n's link up, gives it n's addresses, and
// routes everything through the instance's end.
func (n network) prepareContainerEnd() error {
	c, err := netns.Dial(n.netns)
	if err != nil {
		return err
	}
	defer c.Close()
	if err := c.SetUp(containerLinkName); err != nil {
		return err
	}
	for _, addr := range n.addrs {
		if err := c.AddAddress(containerLinkName, netip.PrefixFrom(addr, addr.BitLen())); err != nil {
			return err
		}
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

// Creates a container's network namespace at path, with nothing allowed.
//
// The namespace holds only loopback, which is down, and keeps the kernel's
// defaults, under which ports below 1024 take privilege. Links created in it
// skip duplicate address checks ([skipAddressChecks]), which allows nothing.
// Nothing is left at path when creating fails.
func createNetns(path string) error {
	if err := netns.Create(path); err != nil {
		return err
	}
	if err := skipAddressChecks(path); err != nil {
		// A namespace left behind is removed when the agent next opens.
		_ = netns.Remove(path)
		return err
	}
	return nil
}

// Turns off duplicate address checks in the network namespace at path.
//
// Links created afterwards skip the check that no other host on the link has
// their addresses. The check delays the link local address of a new link, and
// until it ends the kernel cannot find the instance's end. The container's
// link leads to the instance alone, which assigns every address on it, so no
// other host can have them.
func skipAddressChecks(path string) error {
	return netns.WriteSysctl(path, defaultAcceptDAD, noDAD)
}
