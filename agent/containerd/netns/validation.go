package netns

import (
	"net/netip"

	"github.com/cruciblehq/crux/crex"
)

// Checks that addrs holds at least one address, and that each is an IPv6
// unicast address that is not link local.
//
// A container's link carries only IPv6, and its link local addresses belong
// to the link itself, such as the instance's end at [gatewayAddr]. Fails with
// [ErrInvalidAddress].
func validateContainerAddrs(addrs []netip.Addr) error {
	if len(addrs) == 0 {
		return crex.Newf(ErrInvalidAddress, "the container has no address")
	}
	for _, addr := range addrs {
		if !addr.Is6() || addr.Is4In6() || !addr.IsGlobalUnicast() {
			return crex.Newf(ErrInvalidAddress, "address %s is not an IPv6 unicast address beyond its link", addr)
		}
	}
	return nil
}
