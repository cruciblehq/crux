package manifest

import "github.com/cruciblehq/crux/crex"

// A port number and transport protocol on which a service accepts connections.
//
// The two together are what the kernel binds a listening socket to, so they
// identify the port.
type Port struct {
	Number   uint16   `codec:"port"`     // Port number the service listens on.
	Protocol Protocol `codec:"protocol"` // Transport protocol.
}

// Validates the port.
func (p Port) Validate() error {
	if p.Number == 0 {
		return crex.Newf(ErrInvalidPort, "the port has no number")
	}
	if err := p.Protocol.Validate(); err != nil {
		return crex.Wrap(ErrInvalidPort, err)
	}
	return nil
}
