package control

import (
	"errors"
	"io"
	"net"
	"os"

	"github.com/cruciblehq/crux/codec"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/xnet"
	"github.com/cruciblehq/crux/xos"
)

// Descriptions of errors from control connections.
const (
	descOpen          = "failed to open a companion's control connection"
	descSend          = "failed to send over a companion's control connection"
	descReceive       = "failed to receive over a companion's control connection"
	descReceiveReport = "failed to receive a report from a worker's companion"
	descReceiveNames  = "failed to receive a worker's names from the agent"
)

// Number of sockets that come with a worker's names: one for datagrams and
// one for streams ([Conn.SendNames]).
const nameSockets = 2

// One end of the control connection between the agent and a companion.
//
// The connection is a Unix socket pair that keeps message boundaries
// (SOCK_SEQPACKET), so each message arrives whole. Messages may be sent from
// several goroutines at once, and received from one at a time, since a
// message is sized before it is read.
type Conn struct {
	conn *net.UnixConn // Socket of this end.
}

// Returns the two ends of a new control connection.
//
// Neither end passes to a program the process starts, unless it is passed
// explicitly ([Conn.File]).
func Pair() (*Conn, *Conn, error) {
	a, b, err := xnet.Pair(xnet.SocketSeqpacket)
	if err != nil {
		return nil, nil, crex.From(err).
			Description(descOpen).
			Err()
	}
	return &Conn{conn: a}, &Conn{conn: b}, nil
}

// Returns the end of a control connection on f, which the agent passed to the
// companion.
//
// The end holds a copy of the file descriptor, so the caller still closes f.
// Fails with [ErrInvalidConn] when f is not a Unix socket that keeps message
// boundaries.
func inheritConn(f *os.File) (*Conn, error) {
	conn, err := xnet.FileUnixConn(f, xnet.SocketSeqpacket)
	if err != nil {
		return nil, crex.From(crex.Wrap(ErrInvalidConn, err)).
			Description(descOpen).
			Err()
	}
	return &Conn{conn: conn}, nil
}

// Validates a, the assignment of the companion at the other end, and sends it.
func (c *Conn) SendAssignment(a Assignment) error {
	if err := a.Validate(); err != nil {
		return err
	}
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
func (c *Conn) ReceiveAssignment() (Assignment, error) {
	msg, _, err := c.receive(0)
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

// Validates the worker's names, and sends them to the companion with the sockets
// to answer them on.
//
// packet is a datagram socket and stream a listening stream socket, both open
// in the network namespace of the worker's current container. The companion gets
// copies of them, so the caller still closes its own.
func (c *Conn) SendNames(n Names, packet, stream *os.File) error {
	if err := n.Validate(); err != nil {
		return err
	}
	msg, err := codec.Encode(n, messageFormat)
	if err != nil {
		return crex.From(err).
			Description(descSend).
			Blame(crex.BlameDeveloper).
			Err()
	}
	return c.send(msg, packet, stream)
}

// Waits for the next names the agent sends, and checks them.
//
// Returns the names with the datagram socket and the listening stream socket
// to answer them on, which the caller closes. Fails with io.EOF when the agent
// closes the connection, and with [ErrInvalidNames] when what arrives is not a
// proper message of names with its two sockets.
func (c *Conn) ReceiveNames() (Names, *os.File, *os.File, error) {
	msg, files, err := c.receive(nameSockets)
	if err != nil {
		return Names{}, nil, nil, err
	}
	var n Names
	err = codec.Decode(msg, &n, messageFormat)
	if err == nil {
		err = n.Validate()
	}
	if err != nil {
		xos.CloseAll(files)
		return Names{}, nil, nil, crex.From(crex.Wrap(ErrInvalidNames, err)).
			Description(descReceiveNames).
			Blame(crex.BlameDeveloper).
			Err()
	}
	return n, files[0], files[1], nil
}

// Checks a report and sends it to the agent.
func (c *Conn) SendReport(r Report) error {
	if err := r.Validate(); err != nil {
		return err
	}
	msg, err := codec.Encode(r, messageFormat)
	if err != nil {
		return crex.From(err).
			Description(descSend).
			Blame(crex.BlameDeveloper).
			Err()
	}
	return c.send(msg)
}

// Waits for the companion's next report, and checks it.
//
// Fails with io.EOF when the companion closes the connection, and with
// [ErrInvalidReport] when what arrives is not a proper report.
func (c *Conn) ReceiveReport() (Report, error) {
	msg, _, err := c.receive(0)
	if err != nil {
		return Report{}, err
	}
	var r Report
	if err := codec.Decode(msg, &r, messageFormat); err != nil {
		return Report{}, crex.From(crex.Wrap(ErrInvalidReport, err)).
			Description(descReceiveReport).
			Blame(crex.BlameDeveloper).
			Err()
	}
	if err := r.Validate(); err != nil {
		return Report{}, crex.From(err).
			Description(descReceiveReport).
			Blame(crex.BlameDeveloper).
			Err()
	}
	return r, nil
}

// Sends msg as one message, with copies of the files' descriptors attached.
//
// msg must have at least one byte, since the other end reads an empty message
// as the end of the connection.
func (c *Conn) send(msg []byte, files ...*os.File) error {
	if len(msg) == 0 {
		return crex.Fail(ErrInvalidMessage).
			Description(descSend).
			Reason("the message is empty").
			Blame(crex.BlameDeveloper).
			Err()
	}
	if err := xnet.SendFiles(c.conn, msg, files...); err != nil {
		return crex.From(err).
			Description(descSend).
			Err()
	}
	return nil
}

// Receives the next message, whole, with the count descriptors attached to it.
//
// Waits for a message to arrive. Returns io.EOF once the other end is closed.
// The descriptors arrive closed on exec, so no program cruxw starts inherits
// them. Fails with [ErrInvalidMessage] when the message carries another number
// of descriptors, and closes the ones that arrived.
func (c *Conn) receive(count int) ([]byte, []*os.File, error) {
	msg, files, err := xnet.ReceiveFiles(c.conn, count)
	if errors.Is(err, io.EOF) {
		return nil, nil, err
	}
	if errors.Is(err, xnet.ErrInvalidMessage) {
		return nil, nil, crex.From(crex.Wrap(ErrInvalidMessage, err)).
			Description(descReceive).
			Blame(crex.BlameDeveloper).
			Err()
	}
	if err != nil {
		return nil, nil, crex.From(err).
			Description(descReceive).
			Err()
	}
	if len(files) != count {
		xos.CloseAll(files)
		return nil, nil, crex.Fail(ErrInvalidMessage).
			Description(descReceive).
			Reason("the message carries %d sockets, not %d", crex.Safe(len(files)), crex.Safe(count)).
			Blame(crex.BlameDeveloper).
			Err()
	}
	return msg, files, nil
}

// Returns a copy of this end's file descriptor, to pass to a companion. The
// caller closes it.
func (c *Conn) File() (*os.File, error) {
	f, err := c.conn.File()
	if err != nil {
		return nil, crex.From(err).
			Description(descOpen).
			Err()
	}
	return f, nil
}

// Closes this end, so the other end receives io.EOF.
func (c *Conn) Close() error {
	return crex.From(c.conn.Close()).
		Description("failed to close a companion's control connection").
		Err()
}
