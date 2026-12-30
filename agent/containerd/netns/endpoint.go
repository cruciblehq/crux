package netns

import (
	"net/netip"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest"
)

// An address on the instance that stands for one port of a service.
//
// The instance's firewall sends each new connection to the endpoint's address
// and port on to one of its members, picked at random ([WriteFirewall]). Only
// the endpoint's clients may open such connections, and an endpoint without
// members takes none.
type Endpoint struct {
	Addr    netip.Addr    // Address clients connect to.
	Port    manifest.Port // Port clients connect to.
	Members []netip.Addr  // Addresses of the containers that take the connections.
	Clients []Client      // Containers that may open connections.
}

// Checks that the endpoint's addresses are IPv6, and that its port and clients
// are valid.
//
// Fails with [ErrInvalidEndpoint].
func (e Endpoint) Validate() error {
	if !e.Addr.Is6() {
		return crex.Newf(ErrInvalidEndpoint, "address %s is not an IPv6 address", e.Addr)
	}
	if err := e.Port.Validate(); err != nil {
		return crex.Wrap(ErrInvalidEndpoint, err)
	}
	for _, m := range e.Members {
		if !m.Is6() {
			return crex.Newf(ErrInvalidEndpoint, "member %s is not an IPv6 address", m)
		}
	}
	for _, c := range e.Clients {
		if err := c.Validate(); err != nil {
			return crex.Wrap(ErrInvalidEndpoint, err)
		}
	}
	return nil
}
