//go:build !linux

package netns

import (
	"net"
	"net/netip"
	"runtime"

	"github.com/cruciblehq/crux/crex"
)

// Connection to the routing netlink of one network namespace. Only Linux has
// network namespaces, so no Conn is ever made on this platform.
type Conn struct{}

// Connects to the routing netlink of the calling thread's network namespace.
// Only Linux has network namespaces, so this fails with
// [ErrUnsupportedPlatform].
func DialCurrent() (*Conn, error) {
	return nil, unsupported()
}

// Connects to the routing netlink of a network namespace. Only Linux has
// network namespaces, so this fails with [ErrUnsupportedPlatform].
func Dial(_ string) (*Conn, error) {
	return nil, unsupported()
}

// Closes the connection. Fails with [ErrUnsupportedPlatform].
func (c *Conn) Close() error {
	return unsupported()
}

// Adds a pair of veth links. Fails with [ErrUnsupportedPlatform].
func (c *Conn) AddVeth(_, _, _ string) error {
	return unsupported()
}

// Returns a link's link layer address. Fails with [ErrUnsupportedPlatform].
func (c *Conn) HardwareAddr(_ string) (net.HardwareAddr, error) {
	return nil, unsupported()
}

// Adds a permanent neighbor entry to a link. Fails with [ErrUnsupportedPlatform].
func (c *Conn) AddNeighbor(_ string, _ netip.Addr, _ net.HardwareAddr) error {
	return unsupported()
}

// Brings a link up. Fails with [ErrUnsupportedPlatform].
func (c *Conn) SetUp(_ string) error {
	return unsupported()
}

// Deletes a link. Fails with [ErrUnsupportedPlatform].
func (c *Conn) DeleteLink(_ string) error {
	return unsupported()
}

// Adds an address to a link. Fails with [ErrUnsupportedPlatform].
func (c *Conn) AddAddress(_ string, _ netip.Prefix) error {
	return unsupported()
}

// Adds a route through a link. Fails with [ErrUnsupportedPlatform].
func (c *Conn) AddRoute(_ string, _ netip.Prefix, _ netip.Addr) error {
	return unsupported()
}

// Lists the prefixes of addresses and routes. Fails with
// [ErrUnsupportedPlatform].
func (c *Conn) ListPrefixes() ([]netip.Prefix, error) {
	return nil, unsupported()
}

// Returns the error of every operation on this platform.
func unsupported() error {
	return crex.Newf(ErrUnsupportedPlatform, reasonNoNamespaces, crex.Safe(runtime.GOOS))
}
