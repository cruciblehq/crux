package manifest

import "github.com/cruciblehq/crux/crex"

// Network protocols.
type Protocol string

const (
	ProtocolTCP Protocol = "tcp" // Transmission Control Protocol.
	ProtocolUDP Protocol = "udp" // User Datagram Protocol.
)

// Returns the protocol as plain text.
func (p Protocol) String() string {
	return string(p)
}

// Validates the protocol.
//
// Fails with [ErrInvalidProtocol] when the protocol is not recognized.
func (p Protocol) Validate() error {
	switch p {
	case ProtocolTCP, ProtocolUDP:
		return nil
	}
	return crex.Newf(ErrInvalidProtocol, "protocol %q is neither %s nor %s", p, ProtocolTCP, ProtocolUDP)
}
