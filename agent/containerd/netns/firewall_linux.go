//go:build linux

package netns

import (
	"net/netip"

	"github.com/google/nftables"
	"github.com/google/nftables/binaryutil"
	"github.com/google/nftables/expr"
	"golang.org/x/sys/unix"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest"
)

// Description of errors from changing the firewall.
const descWriteFirewall = "failed to update the instance's firewall"

// Name of the agent's nftables table on the instance.
const firewallTable = "cruxd"

// The register every rule loads a value into before comparing it. Each rule
// compares one value at a time, so one register is enough.
const firewallRegister = 1

// Where the source and destination addresses sit in an IPv6 header, and how
// long they are.
const (
	ipv6SourceOffset      = 8
	ipv6DestinationOffset = 24
	ipv6AddrLen           = 16
)

// Where the destination port sits in a TCP or UDP header, and how long it is.
const (
	destinationPortOffset = 2
	portLen               = 2
)

// How long the kernel's buffer for a link's name is, including the NUL at the
// end. Comparing all of it matches the name exactly, not only its start.
const linkNameLen = unix.IFNAMSIZ

// Tells conntrack to give a connection's addresses as its first packet had
// them, before destination NAT changed them (IP_CT_DIR_ORIGINAL in the
// kernel). The rules use it to see which endpoint a connection was for.
const ctDirectionOriginal = 0

// The number IPv6 headers use for each protocol a port can have.
var protocolNumbers = map[manifest.Protocol]byte{
	manifest.ProtocolTCP: unix.IPPROTO_TCP,
	manifest.ProtocolUDP: unix.IPPROTO_UDP,
}

// Puts the firewall of the calling thread's network namespace back to the
// baseline, which lets no traffic reach or leave any container.
func ResetFirewall() error {
	return writeFirewall(nil)
}

// Rewrites the firewall of the calling thread's network namespace so that the
// clients of endpoints can reach them, and nothing else can reach or leave any
// container.
//
// Fails with [ErrInvalidEndpoint] when an endpoint is not valid.
func WriteFirewall(endpoints []Endpoint) error {
	for _, e := range endpoints {
		if err := e.Validate(); err != nil {
			return crex.From(err).
				Description(descWriteFirewall).
				Err()
		}
	}
	return writeFirewall(endpoints)
}

// Rewrites the firewall of the calling thread's network namespace with
// endpoints, which are valid.
func writeFirewall(endpoints []Endpoint) error {
	c, err := nftables.New()
	if err != nil {
		return firewallError(err)
	}
	return applyFirewall(c, endpoints)
}

// Replaces the agent's nftables table with one built from endpoints.
//
// The table has four chains. The input and output chains keep containers away
// from the instance itself. The forward chain decides which connections between
// containers are allowed. The prerouting chain sends each connection to an
// endpoint on to one of the members behind it. Without endpoints, the table is
// the baseline, which drops every packet to or from a container. The whole
// table is replaced in one transaction, so no packet ever meets a table that
// is partially built. The table also stays in place when the agent stops, so
// containers remain closed off while it restarts.
func applyFirewall(c *nftables.Conn, endpoints []Endpoint) error {
	table := &nftables.Table{
		Family: nftables.TableFamilyINet,
		Name:   firewallTable,
	}
	// Adding the table first lets the deletion succeed when it does not exist.
	c.AddTable(table)
	c.DelTable(table)
	c.AddTable(table)
	addInputChain(c, table)
	addOutputChain(c, table, endpoints)
	addForwardChain(c, table, endpoints)
	if err := addDestinationNATChain(c, table, endpoints); err != nil {
		return firewallError(err)
	}
	if err := c.Flush(); err != nil {
		return firewallError(err)
	}
	return nil
}

// Adds the chain that stops containers from reaching the instance itself.
func addInputChain(c *nftables.Conn, table *nftables.Table) {
	chain := addFilterChain(c, table, "input", nftables.ChainHookInput, nftables.ChainPolicyAccept)
	addRule(c, chain, linkMatch(expr.MetaKeyIIFNAME), verdict(expr.VerdictDrop))
}

// Adds the chain that stops the instance from sending anything to containers.
//
// When endpoints allow connections, there is one exception. When the forward
// chain refuses a packet of a connection it had allowed, such as one whose
// member has gone, the instance answers with a reset. That reply belongs to
// the connection, so it is let through, and the container learns at once that
// the connection is gone.
func addOutputChain(c *nftables.Conn, table *nftables.Table, endpoints []Endpoint) {
	chain := addFilterChain(c, table, "output", nftables.ChainHookOutput, nftables.ChainPolicyAccept)
	if len(endpoints) > 0 {
		addRule(c, chain, linkMatch(expr.MetaKeyOIFNAME), ctStateMatch(expr.CtStateBitESTABLISHED|expr.CtStateBitRELATED), verdict(expr.VerdictAccept))
	}
	addRule(c, chain, linkMatch(expr.MetaKeyOIFNAME), verdict(expr.VerdictDrop))
}

// Adds the chain that decides which connections between containers are allowed.
//
// Anything the chain does not accept is dropped, so without endpoints the
// instance forwards nothing. A new connection is allowed when it comes from a
// client's own link and address, goes to an endpoint's address and port, and
// has been sent on to a container, which only happens when the endpoint has a
// member. Once allowed, the rest of the connection passes in both directions.
// If the member behind a connection goes away, the connection's packets no
// longer lead to a container. When endpoints allow connections, those packets
// are refused with a reset, so the client finds out straight away instead of
// waiting for a timeout.
func addForwardChain(c *nftables.Conn, table *nftables.Table, endpoints []Endpoint) {
	chain := addFilterChain(c, table, "forward", nftables.ChainHookForward, nftables.ChainPolicyDrop)
	if len(endpoints) == 0 {
		return
	}
	addRule(c, chain, linkMatch(expr.MetaKeyIIFNAME), linkMatch(expr.MetaKeyOIFNAME), ctStateMatch(expr.CtStateBitESTABLISHED|expr.CtStateBitRELATED), verdict(expr.VerdictAccept))
	for _, e := range endpoints {
		for _, client := range e.Clients {
			for _, addr := range client.Addrs {
				addRule(c, chain,
					linkIs(expr.MetaKeyIIFNAME, client.Link),
					ipv6Match(),
					addrMatch(ipv6SourceOffset, addr),
					ctStateMatch(expr.CtStateBitNEW),
					ctOriginalDestinationMatch(e.Addr),
					portMatch(e.Port),
					linkMatch(expr.MetaKeyOIFNAME),
					verdict(expr.VerdictAccept),
				)
			}
		}
	}
	addRule(c, chain, linkMatch(expr.MetaKeyIIFNAME), protocolMatch(unix.IPPROTO_TCP), []expr.Any{&expr.Reject{Type: unix.NFT_REJECT_TCP_RST}})
	addRule(c, chain, linkMatch(expr.MetaKeyIIFNAME), []expr.Any{&expr.Reject{Type: unix.NFT_REJECT_ICMPX_UNREACH, Code: unix.NFT_REJECT_ICMPX_ADMIN_PROHIBITED}})
}

// Adds the chain that sends each new connection to an endpoint on to one of
// its members, picked at random.
//
// Only the destination address changes. The port stays the same, since every
// member listens on the port the endpoint stands for. An endpoint with no
// member gets no rule, so connections to it go nowhere.
func addDestinationNATChain(c *nftables.Conn, table *nftables.Table, endpoints []Endpoint) error {
	accept := nftables.ChainPolicyAccept
	chain := c.AddChain(&nftables.Chain{
		Name:     "prerouting",
		Table:    table,
		Type:     nftables.ChainTypeNAT,
		Hooknum:  nftables.ChainHookPrerouting,
		Priority: nftables.ChainPriorityNATDest,
		Policy:   &accept,
	})
	for _, e := range endpoints {
		if len(e.Members) == 0 {
			continue
		}
		members, err := addMemberMap(c, table, e.Members)
		if err != nil {
			return err
		}
		addRule(c, chain,
			linkMatch(expr.MetaKeyIIFNAME),
			ipv6Match(),
			addrMatch(ipv6DestinationOffset, e.Addr),
			portMatch(e.Port),
			[]expr.Any{
				&expr.Numgen{Register: firewallRegister, Modulus: uint32(len(e.Members)), Type: unix.NFT_NG_RANDOM},
				&expr.Lookup{SourceRegister: firewallRegister, DestRegister: firewallRegister, IsDestRegSet: true, SetName: members.Name, SetID: members.ID},
				&expr.NAT{Type: expr.NATTypeDestNAT, Family: unix.NFPROTO_IPV6, RegAddrMin: firewallRegister},
			},
		)
	}
	return nil
}

// Adds a map from the numbers 0, 1, 2, and so on to the members' addresses,
// so a random number picks a member.
func addMemberMap(c *nftables.Conn, table *nftables.Table, members []netip.Addr) (*nftables.Set, error) {
	set := &nftables.Set{
		Table:     table,
		Anonymous: true,
		Constant:  true,
		IsMap:     true,
		KeyType:   nftables.TypeInteger,
		DataType:  nftables.TypeIP6Addr,
	}
	elements := make([]nftables.SetElement, 0, len(members))
	for i, m := range members {
		elements = append(elements, nftables.SetElement{
			Key: binaryutil.NativeEndian.PutUint32(uint32(i)),
			Val: m.AsSlice(),
		})
	}
	if err := c.AddSet(set, elements); err != nil {
		return nil, err
	}
	return set, nil
}

// Adds a filter chain on the given hook. Packets that no rule decides get the
// chain's policy.
func addFilterChain(c *nftables.Conn, table *nftables.Table, name string, hook *nftables.ChainHook, policy nftables.ChainPolicy) *nftables.Chain {
	return c.AddChain(&nftables.Chain{
		Name:     name,
		Table:    table,
		Type:     nftables.ChainTypeFilter,
		Hooknum:  hook,
		Priority: nftables.ChainPriorityFilter,
		Policy:   &policy,
	})
}

// Adds a rule made of the given parts, one after another.
func addRule(c *nftables.Conn, chain *nftables.Chain, parts ...[]expr.Any) {
	var exprs []expr.Any
	for _, p := range parts {
		exprs = append(exprs, p...)
	}
	c.AddRule(&nftables.Rule{
		Table: chain.Table,
		Chain: chain,
		Exprs: exprs,
	})
}

// Matches a packet that arrives on, or leaves through, a container's link.
//
// key says which of the two to look at. Every container link's name starts
// with [LinkNamePrefix], so comparing that start is enough.
func linkMatch(key expr.MetaKey) []expr.Any {
	return []expr.Any{
		&expr.Meta{Key: key, Register: firewallRegister},
		&expr.Cmp{Op: expr.CmpOpEq, Register: firewallRegister, Data: []byte(LinkNamePrefix)},
	}
}

// Matches a packet that arrives on, or leaves through, the link with exactly
// the given name. key says which of the two to look at.
func linkIs(key expr.MetaKey, name string) []expr.Any {
	data := make([]byte, linkNameLen)
	copy(data, name)
	return []expr.Any{
		&expr.Meta{Key: key, Register: firewallRegister},
		&expr.Cmp{Op: expr.CmpOpEq, Register: firewallRegister, Data: data},
	}
}

// Matches an IPv6 packet. Rules that read IPv6 header fields need it, since
// the table also sees IPv4.
func ipv6Match() []expr.Any {
	return []expr.Any{
		&expr.Meta{Key: expr.MetaKeyNFPROTO, Register: firewallRegister},
		&expr.Cmp{Op: expr.CmpOpEq, Register: firewallRegister, Data: []byte{unix.NFPROTO_IPV6}},
	}
}

// Matches an IPv6 packet whose source or destination address, depending on
// offset, is addr.
func addrMatch(offset uint32, addr netip.Addr) []expr.Any {
	return []expr.Any{
		&expr.Payload{DestRegister: firewallRegister, Base: expr.PayloadBaseNetworkHeader, Offset: offset, Len: ipv6AddrLen},
		&expr.Cmp{Op: expr.CmpOpEq, Register: firewallRegister, Data: addr.AsSlice()},
	}
}

// Matches a packet of the given transport protocol, such as TCP.
func protocolMatch(proto byte) []expr.Any {
	return []expr.Any{
		&expr.Meta{Key: expr.MetaKeyL4PROTO, Register: firewallRegister},
		&expr.Cmp{Op: expr.CmpOpEq, Register: firewallRegister, Data: []byte{proto}},
	}
}

// Matches a packet sent to the given port, checking both its protocol and
// its number.
func portMatch(p manifest.Port) []expr.Any {
	return append(protocolMatch(protocolNumbers[p.Protocol]),
		&expr.Payload{DestRegister: firewallRegister, Base: expr.PayloadBaseTransportHeader, Offset: destinationPortOffset, Len: portLen},
		&expr.Cmp{Op: expr.CmpOpEq, Register: firewallRegister, Data: binaryutil.BigEndian.PutUint16(p.Number)},
	)
}

// Matches a packet whose connection is in any of the given conntrack states,
// such as new or established.
func ctStateMatch(states uint32) []expr.Any {
	return []expr.Any{
		&expr.Ct{Register: firewallRegister, Key: expr.CtKeySTATE},
		&expr.Bitwise{SourceRegister: firewallRegister, DestRegister: firewallRegister, Len: 4, Mask: binaryutil.NativeEndian.PutUint32(states), Xor: binaryutil.NativeEndian.PutUint32(0)},
		&expr.Cmp{Op: expr.CmpOpNeq, Register: firewallRegister, Data: binaryutil.NativeEndian.PutUint32(0)},
	}
}

// Matches a packet whose connection was first sent to addr, before destination
// NAT changed where it goes.
func ctOriginalDestinationMatch(addr netip.Addr) []expr.Any {
	return []expr.Any{
		&expr.Ct{Register: firewallRegister, Key: expr.CtKeyDST, Direction: ctDirectionOriginal},
		&expr.Cmp{Op: expr.CmpOpEq, Register: firewallRegister, Data: addr.AsSlice()},
	}
}

// Ends a rule with the given verdict, such as accept or drop.
func verdict(v expr.VerdictKind) []expr.Any {
	return []expr.Any{&expr.Verdict{Kind: v}}
}

// Describes a failure to replace the firewall's table.
func firewallError(err error) error {
	return crex.From(crex.Explain(err)).
		Description(descWriteFirewall).
		Reason("the table %s could not be replaced", firewallTable).
		Err()
}
