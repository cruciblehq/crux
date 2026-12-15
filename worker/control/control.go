package control

import (
	"errors"
	"io"
	"net"
	"os"

	"github.com/cruciblehq/crux/codec"
	"github.com/cruciblehq/crux/crex"
)

// Descriptions of errors from control connections.
const (
	descSend = "cannot send over the control connection of a server"
)

// One end of the control connection between the agent and a server.
//
// The connection is a Unix socket pair that keeps message boundaries
// (SOCK_SEQPACKET), so each message arrives whole. Messages may be sent from
// several goroutines at once, and received from one at a time, since a
// message is sized before it is read.
type Control struct {
	conn *net.UnixConn // Socket of this end.
}

// Sends a, the assignment of the server at the other end.
func (c *Control) SendAssignment(a Assignment) error {
	msg, err := codec.Encode(a, messageFormat)
	if err != nil {
		return crex.From(err).
			Description(descSend).
			Blame(crex.BlameDeveloper).
			Err()
	}
	return c.send(msg)
}

// Receives the assignment that the agent sends first, and checks it.
//
// Fails with io.EOF when the agent closes the connection before sending one,
// and with [ErrInvalidAssignment] when what arrives is not a valid assignment.
func (c *Control) ReceiveAssignment() (Assignment, error) {
	msg, err := c.receive()
	if err != nil {
		return Assignment{}, crex.From(err).
			Reason("no assignment arrived from the agent").
			Err()
	}
	var a Assignment
	if err := codec.Decode(msg, &a, messageFormat); err != nil {
		return Assignment{}, crex.Wrap(ErrInvalidAssignment, err)
	}
	if err := a.Validate(); err != nil {
		return Assignment{}, err
	}
	return a, nil
}

// Waits for the other end to close the connection.
//
// The agent sends nothing after the assignment, so a message fails with
// [ErrInvalidMessage].
func (c *Control) AwaitClose() error {
	_, err := c.receive()
	if errors.Is(err, io.EOF) {
		return nil
	}
	if err != nil {
		return err
	}
	return crex.Fail(ErrInvalidMessage).
		Description("cannot receive over the control connection of a server").
		Reason("a message arrived after the assignment").
		Blame(crex.BlameDeveloper).
		Err()
}

// Sends msg as one message.
//
// msg must have at least one byte, since the other end reads an empty message
// as the end of the connection.
func (c *Control) send(msg []byte) error {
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

// Returns a copy of the file descriptor of this end, to pass to a server.
// The caller closes it.
func (c *Control) File() (*os.File, error) {
	f, err := c.conn.File()
	if err != nil {
		return nil, crex.From(err).
			Description("cannot open the control connection of a server").
			Err()
	}
	return f, nil
}

// Closes this end, so the other end receives io.EOF.
func (c *Control) Close() error {
	return crex.From(c.conn.Close()).
		Description("cannot close the control connection of a server").
		Err()
}
