//go:build linux

package netns

import (
	"net"
	"net/netip"

	"github.com/jsimonetti/rtnetlink/v2"
	"github.com/jsimonetti/rtnetlink/v2/driver"
	"github.com/mdlayher/netlink"
	"golang.org/x/sys/unix"

	"github.com/cruciblehq/crux/crex"
)

// Descriptions of errors for some methods of [Conn].
const (
	descDial         = "failed to connect to the routing netlink"
	descAddVeth      = "failed to add a veth pair"
	descSetUp        = "failed to bring a link up"
	descAddAddress   = "failed to add an address"
	descAddRoute     = "failed to add a route"
	descAddNeighbor  = "failed to add a neighbor"
	descHardwareAddr = "failed to read a link's link layer address"
	descDeleteLink   = "failed to delete a link"
	descListPrefixes = "failed to list addresses and routes"
	descCloseNetlink = "failed to close the routing netlink connection"
)

// Connection to one network namespace's routing netlink.
//
// Changes and lists the namespace's links, addresses, and routes, as the ip
// command does. Addresses and routes take [netip.Addr] and [netip.Prefix]
// values of either family. A Conn is safe for concurrent use, and must be
// closed when no longer needed.
type Conn struct {
	c *rtnetlink.Conn // Routing netlink connection.
}

// Connects to the routing netlink of the calling thread's network namespace.
func DialCurrent() (*Conn, error) {
	c, err := rtnetlink.Dial(nil)
	if err != nil {
		return nil, crex.From(crex.Explain(err)).
			Description(descDial).
			Err()
	}
	return &Conn{c: c}, nil
}

// Connects to the routing netlink of the network namespace mounted at path.
//
// The connection stays in that namespace, whichever namespace the calling
// thread moves to.
func Dial(path string) (*Conn, error) {
	fd, err := openNamespace(descDial, path)
	if err != nil {
		return nil, err
	}
	defer unix.Close(fd)
	c, err := rtnetlink.Dial(&netlink.Config{NetNS: fd})
	if err != nil {
		return nil, crex.From(crex.Explain(err)).
			Description(descDial).
			Reason("the namespace at %s could not be joined", path).
			Err()
	}
	return &Conn{c: c}, nil
}

// Opens the network namespace mounted at path, describing failures with desc.
func openNamespace(desc, path string) (int, error) {
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_CLOEXEC, 0)
	if err != nil {
		return 0, crex.From(crex.Explain(err)).
			Description(desc).
			Reason(reasonOpenNamespace, path).
			Err()
	}
	return fd, nil
}

// Closes the connection.
func (c *Conn) Close() error {
	if err := c.c.Close(); err != nil {
		return crex.From(err).
			Description(descCloseNetlink).
			Err()
	}
	return nil
}

// Adds a pair of veth links, both down.
//
// Link name is in c's namespace, and link peer in the network namespace
// mounted at peerNamespace. What one end sends, the other receives. Deleting
// either end deletes both, and so does deleting the namespace that holds one.
func (c *Conn) AddVeth(name, peer, peerNamespace string) error {
	fd, err := openNamespace(descAddVeth, peerNamespace)
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	err = c.c.Link.New(&rtnetlink.LinkMessage{
		Family: unix.AF_UNSPEC,
		Attributes: &rtnetlink.LinkAttributes{
			Name: name,
			Info: &rtnetlink.LinkInfo{
				Kind: (&driver.Veth{}).Kind(),
				Data: &driver.Veth{
					PeerInfo: &rtnetlink.LinkMessage{
						Family: unix.AF_UNSPEC,
						Attributes: &rtnetlink.LinkAttributes{
							Name:  peer,
							NetNS: rtnetlink.NetNSForFD(uint32(fd)),
						},
					},
				},
			},
		},
	})
	if err != nil {
		return crex.From(crex.Explain(err)).
			Description(descAddVeth).
			Reason("link %s could not be added", name).
			Detail("peer", peer).
			Err()
	}
	return nil
}

// Brings link name up.
func (c *Conn) SetUp(name string) error {
	err := c.c.Link.Set(&rtnetlink.LinkMessage{
		Family: unix.AF_UNSPEC,
		Flags:  unix.IFF_UP,
		Change: unix.IFF_UP,
		Attributes: &rtnetlink.LinkAttributes{
			Name: name,
		},
	})
	if err != nil {
		return crex.From(crex.Explain(err)).
			Description(descSetUp).
			Reason("link %s could not be brought up", name).
			Err()
	}
	return nil
}

// Deletes link name.
//
// Deleting one end of a veth pair deletes the other, and the routes through
// either go with them.
func (c *Conn) DeleteLink(name string) error {
	msg := &rtnetlink.LinkMessage{
		Family: unix.AF_UNSPEC,
		Attributes: &rtnetlink.LinkAttributes{
			Name: name,
		},
	}
	if _, err := c.c.Execute(msg, unix.RTM_DELLINK, netlink.Request|netlink.Acknowledge); err != nil {
		return crex.From(crex.Explain(err)).
			Description(descDeleteLink).
			Reason("link %s could not be deleted", name).
			Err()
	}
	return nil
}

// Adds addr to link name.
//
// addr holds the address and the length of its prefix on the link. The
// address is usable at once, since the kernel skips the check that no
// other host on the link has it. The caller must know that none has.
func (c *Conn) AddAddress(name string, addr netip.Prefix) error {
	index, err := c.index(descAddAddress, name)
	if err != nil {
		return err
	}
	ip := net.IP(addr.Addr().AsSlice())
	err = c.c.Address.New(&rtnetlink.AddressMessage{
		Family:       family(addr.Addr()),
		PrefixLength: uint8(addr.Bits()),
		Scope:        scope(addr.Addr()),
		Index:        index,
		Attributes: &rtnetlink.AddressAttributes{
			Address: ip,
			Local:   ip,
			Flags:   unix.IFA_F_NODAD,
		},
	})
	if err != nil {
		return crex.From(crex.Explain(err)).
			Description(descAddAddress).
			Reason("address %s could not be added to link %s", addr, name).
			Err()
	}
	return nil
}

// Returns link name's link layer address.
func (c *Conn) HardwareAddr(name string) (net.HardwareAddr, error) {
	link, err := c.link(descHardwareAddr, name)
	if err != nil {
		return nil, err
	}
	if link.Attributes == nil || len(link.Attributes.Address) == 0 {
		return nil, crex.Fail(nil).
			Description(descHardwareAddr).
			Reason("link %s has no link layer address", name).
			Blame(crex.BlameSystem).
			Err()
	}
	return link.Attributes.Address, nil
}

// Adds a permanent neighbor entry to link name that maps addr to the link
// layer address mac.
//
// The kernel sends packets for addr on the link to mac, and never asks the
// link which link layer address holds addr.
func (c *Conn) AddNeighbor(name string, addr netip.Addr, mac net.HardwareAddr) error {
	index, err := c.index(descAddNeighbor, name)
	if err != nil {
		return err
	}
	err = c.c.Neigh.New(&rtnetlink.NeighMessage{
		Family: uint16(family(addr)),
		Index:  index,
		State:  unix.NUD_PERMANENT,
		Type:   unix.RTN_UNICAST,
		Attributes: &rtnetlink.NeighAttributes{
			Address:   net.IP(addr.AsSlice()),
			LLAddress: mac,
			IfIndex:   index,
		},
	})
	if err != nil {
		return crex.From(crex.Explain(err)).
			Description(descAddNeighbor).
			Reason("neighbor %s could not be added to link %s", addr, name).
			Err()
	}
	return nil
}

// Adds a route to dst through link name.
//
// The route goes by way of the router at via, or straight to the destination
// on the link when via is the zero [netip.Addr].
func (c *Conn) AddRoute(name string, dst netip.Prefix, via netip.Addr) error {
	index, err := c.index(descAddRoute, name)
	if err != nil {
		return err
	}
	msg := &rtnetlink.RouteMessage{
		Family:    family(dst.Addr()),
		DstLength: uint8(dst.Bits()),
		Table:     unix.RT_TABLE_MAIN,
		Protocol:  unix.RTPROT_STATIC,
		Scope:     unix.RT_SCOPE_LINK,
		Type:      unix.RTN_UNICAST,
		Attributes: rtnetlink.RouteAttributes{
			Dst:      net.IP(dst.Addr().AsSlice()),
			OutIface: index,
		},
	}
	if via.IsValid() {
		msg.Scope = unix.RT_SCOPE_UNIVERSE
		msg.Attributes.Gateway = net.IP(via.AsSlice())
	}
	if err := c.c.Route.Add(msg); err != nil {
		return crex.From(crex.Explain(err)).
			Description(descAddRoute).
			Reason("the route to %s could not be added to link %s", dst, name).
			Err()
	}
	return nil
}

// Returns the prefixes of the addresses and routes in c's namespace.
//
// Each address gives its prefix, and each route its destination, from every
// routing table. Default routes are left out.
func (c *Conn) ListPrefixes() ([]netip.Prefix, error) {
	addrs, err := c.c.Address.List()
	if err != nil {
		return nil, listError(err, "the addresses could not be listed")
	}
	routes, err := c.c.Route.List()
	if err != nil {
		return nil, listError(err, "the routes could not be listed")
	}
	prefixes := make([]netip.Prefix, 0, len(addrs)+len(routes))
	for _, a := range addrs {
		if a.Attributes != nil {
			prefixes = appendPrefix(prefixes, a.Attributes.Address, a.PrefixLength)
		}
	}
	for _, r := range routes {
		prefixes = appendPrefix(prefixes, r.Attributes.Dst, r.DstLength)
	}
	return prefixes, nil
}

// Returns the error of listing that failed with err, for reason.
func listError(err error, reason string) error {
	return crex.From(crex.Explain(err)).
		Description(descListPrefixes).
		Reason(reason).
		Err()
}

// Appends ip, with bits as its prefix length, to prefixes.
//
// A missing ip, as in a default route, is skipped.
func appendPrefix(prefixes []netip.Prefix, ip net.IP, bits uint8) []netip.Prefix {
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		return prefixes
	}
	return append(prefixes, netip.PrefixFrom(addr.Unmap(), int(bits)))
}

// Returns the index of link name, and describes its failure with desc.
func (c *Conn) index(desc, name string) (uint32, error) {
	link, err := c.link(desc, name)
	if err != nil {
		return 0, err
	}
	return link.Index, nil
}

// Returns the kernel's description of link name, and describes its failure
// with desc.
func (c *Conn) link(desc, name string) (*rtnetlink.LinkMessage, error) {
	msg := &rtnetlink.LinkMessage{
		Family: unix.AF_UNSPEC,
		Attributes: &rtnetlink.LinkAttributes{
			Name: name,
		},
	}
	msgs, err := c.c.Execute(msg, unix.RTM_GETLINK, netlink.Request)
	if err != nil {
		return nil, crex.From(crex.Explain(err)).
			Description(desc).
			Reason("link %s could not be found", name).
			Err()
	}
	for _, m := range msgs {
		if link, ok := m.(*rtnetlink.LinkMessage); ok {
			return link, nil
		}
	}
	return nil, crex.Fail(ErrLinkNotFound).
		Description(desc).
		Reason("the kernel answered with no link named %s", name).
		Blame(crex.BlameSystem).
		Err()
}

// Returns the address's family.
func family(addr netip.Addr) uint8 {
	if addr.Is4() {
		return unix.AF_INET
	}
	return unix.AF_INET6
}

// Returns the address's scope.
//
// The scope is the link for a link local address, and everywhere otherwise.
func scope(addr netip.Addr) uint8 {
	if addr.IsLinkLocalUnicast() {
		return unix.RT_SCOPE_LINK
	}
	return unix.RT_SCOPE_UNIVERSE
}
