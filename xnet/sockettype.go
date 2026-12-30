package xnet

import "github.com/cruciblehq/crux/crex"

// How a socket carries data.
type SocketType string

const (
	SocketStream    SocketType = "stream"    // Bytes with no boundaries, on a connection.
	SocketDatagram  SocketType = "datagram"  // Messages, each whole, with no connection needed.
	SocketSeqpacket SocketType = "seqpacket" // Messages, each whole and in order, on a connection.
)

// Returns the type as plain text.
func (t SocketType) String() string {
	return string(t)
}

// Checks that the type is one of the types this package knows.
//
// Fails with [ErrInvalidSocketType].
func (t SocketType) Validate() error {
	switch t {
	case SocketStream, SocketDatagram, SocketSeqpacket:
		return nil
	}
	return crex.Newf(ErrInvalidSocketType, "socket type %q is not stream, datagram, or seqpacket", t)
}
