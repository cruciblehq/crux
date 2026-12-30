//go:build linux

package netns

import (
	"crypto/rand"
	"fmt"
	"net"
	"net/netip"
	"strings"

	"github.com/cruciblehq/crux/crex"
)

// Description of errors from [Conn.AddLinkToNamespace].
const descAddLinkToNamespace = "failed to add a link to a container's network namespace"

// Name of the container's end of every link, in the container's network namespace.
const containerLinkName = "eth0"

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

// Joins a container's network namespace to the instance with a link, and
// returns the name of the instance's end.
//
// The link is a veth pair. The connection is to the instance's namespace, and
// path is where the container's namespace is mounted. The instance's end gets
// a random name that starts with [LinkNamePrefix], so the firewall closes it
// off, and the address [gatewayAddr]. The container's end, [containerLinkName],
// gets addrs and a default route to the instance's end. The instance routes
// each netip.Addr of addrs to its end. Each end knows the other's link layer
// address from a permanent neighbor entry, so nothing on the link ever needs
// neighbor discovery. When a step fails, the pair is deleted. Fails with
// [ErrInvalidAddress] when addrs is not valid ([validateContainerAddrs]).
func (c *Conn) AddLinkToNamespace(path string, addrs []netip.Addr) (string, error) {
	if err := validateContainerAddrs(addrs); err != nil {
		return "", crex.From(err).
			Description(descAddLinkToNamespace).
			Err()
	}
	link := randomLinkName()
	if err := c.AddVeth(link, containerLinkName, path); err != nil {
		return "", err
	}
	if err := c.prepareBothEnds(link, path, addrs); err != nil {
		// If this fails, deleting the container's namespace deletes the pair.
		_ = c.DeleteLink(link)
		return "", err
	}
	return link, nil
}

// Sets up both ends of link, which joins the instance to the container's
// network namespace at path, with addrs as the container's addresses.
func (c *Conn) prepareBothEnds(link, path string, addrs []netip.Addr) error {
	container, err := Dial(path)
	if err != nil {
		return err
	}
	defer container.Close()
	instanceMAC, err := c.HardwareAddr(link)
	if err != nil {
		return err
	}
	containerMAC, err := container.HardwareAddr(containerLinkName)
	if err != nil {
		return err
	}
	if err := c.prepareInstanceEnd(link, addrs, containerMAC); err != nil {
		return err
	}
	return container.prepareContainerEnd(addrs, instanceMAC)
}

// Sets up the instance's end of a container's link.
//
// The link comes up with [gatewayAddr], and the instance gets a route to each
// of the container's addresses through it. containerMAC, the container end's
// link layer address, goes into the neighbor entries for those addresses.
func (c *Conn) prepareInstanceEnd(link string, addrs []netip.Addr, containerMAC net.HardwareAddr) error {
	if err := c.SetUp(link); err != nil {
		return err
	}
	if err := c.AddAddress(link, netip.PrefixFrom(gatewayAddr, linkLocalBits)); err != nil {
		return err
	}
	for _, addr := range addrs {
		if err := c.AddNeighbor(link, addr, containerMAC); err != nil {
			return err
		}
		if err := c.AddRoute(link, netip.PrefixFrom(addr, addr.BitLen()), netip.Addr{}); err != nil {
			return err
		}
	}
	return nil
}

// Sets up the container's end of its link, through a connection to the
// container's network namespace.
//
// The link comes up with addrs, and a default route sends everything to the
// instance's end. instanceMAC, the instance end's link layer address, goes
// into the neighbor entry for [gatewayAddr].
func (c *Conn) prepareContainerEnd(addrs []netip.Addr, instanceMAC net.HardwareAddr) error {
	if err := c.SetUp(containerLinkName); err != nil {
		return err
	}
	for _, addr := range addrs {
		if err := c.AddAddress(containerLinkName, netip.PrefixFrom(addr, addr.BitLen())); err != nil {
			return err
		}
	}
	if err := c.AddNeighbor(containerLinkName, gatewayAddr, instanceMAC); err != nil {
		return err
	}
	return c.AddRoute(containerLinkName, everyIPv6Addr, gatewayAddr)
}

// Returns a random name for the instance's end of a container's link.
//
// The name has 55 random bits, so no two of the instance's links get the same.
func randomLinkName() string {
	random := strings.ToLower(rand.Text())
	return fmt.Sprintf("%s%s", LinkNamePrefix, random[:maxLinkNameLen-len(LinkNamePrefix)])
}
