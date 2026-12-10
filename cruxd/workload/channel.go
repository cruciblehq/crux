package workload

import (
	"net"
	"os"

	"github.com/cruciblehq/crux/utils/crex"
)

// Descriptions of errors from channels.
const (
	descSend    = "cannot send over the channel to a companion"
	descReceive = "cannot receive over the channel to a companion"
	descChannel = "cannot open the channel to a companion"
)

// One end of the channel between the agent and a companion.
//
// The channel is a Unix socket pair that keeps message boundaries
// (SOCK_SEQPACKET), so each message arrives whole. send may be called from
// several goroutines at once, receive from one at a time, since it sizes a
// message before reading it.
type channel struct {
	conn *net.UnixConn // Socket of this end.
}

// Sends msg as one message.
//
// msg must have at least one byte, since the other end reads an empty message
// as the end of the channel.
func (c *channel) send(msg []byte) error {
	if len(msg) == 0 {
		return crex.Fail(ErrInvalidMessage).
			Description(descSend).
			Reason("the message is empty").
			Blame(crex.BlameDeveloper).
			Err()
	}
	if _, err := c.conn.Write(msg); err != nil {
		return crex.From(crex.Explain(err)).
			Description(descSend).
			Err()
	}
	return nil
}

// Returns a copy of the file descriptor of this end, to pass to a companion.
// The caller closes it.
func (c *channel) file() (*os.File, error) {
	f, err := c.conn.File()
	if err != nil {
		return nil, crex.From(err).
			Description(descChannel).
			Err()
	}
	return f, nil
}

// Closes this end, so the other end receives io.EOF.
func (c *channel) Close() error {
	return crex.From(c.conn.Close()).
		Description("cannot close the channel to a companion").
		Err()
}
