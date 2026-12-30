package netns

import (
	"net/netip"
	"strings"

	"github.com/cruciblehq/crux/crex"
)

// A container that may connect to an endpoint.
//
// The firewall knows the container by its link to the instance and its
// addresses. A connection counts as the container's only when it arrives on
// that link from one of those addresses, so no container can pose as another.
type Client struct {
	Link  string       // Name of the instance's end of the container's link.
	Addrs []netip.Addr // The container's addresses.
}

// Checks that the client's link is a container's link ([LinkNamePrefix]), and
// that its addresses are IPv6.
//
// Fails with [ErrInvalidClient].
func (c Client) Validate() error {
	if !strings.HasPrefix(c.Link, LinkNamePrefix) {
		return crex.Newf(ErrInvalidClient, "link %q is not a container's link", c.Link)
	}
	for _, addr := range c.Addrs {
		if !addr.Is6() {
			return crex.Newf(ErrInvalidClient, "address %s of link %q is not an IPv6 address", addr, c.Link)
		}
	}
	return nil
}
