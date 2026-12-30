package server

import (
	"context"
	"encoding/binary"
	"io"
	"log/slog"
	"net"
	"os"
	"sync"
	"time"

	"github.com/cruciblehq/crux/companion/control"
	"github.com/cruciblehq/crux/crex"
)

// TTL of the DNS server's answers, in seconds..
//
// A worker's names never change while its container runs. A new container gets
// a network namespace of its own, with a new DNS server and no caches, so an
// answer can be cached for as long as the container lives.
const nameTTL = 1<<31 - 1 // The longest TTL allowed by DNS (RFC 2181).

// Largest DNS message the DNS server reads.
const maxMessageSize = 65535 // The most a UDP datagram, or a message after its two byte length on a stream, can carry.

// Description of errors from taking the DNS server's sockets.
const descServeNames = "failed to answer a worker's DNS queries"

// The DNS server of a worker, for one container at a time.
//
// Each time the worker's container starts, the agent sends the worker's names
// with the sockets to answer them on ([control.Conn.ReceiveNames]). The server
// then answers on those sockets, from those names, and closes the ones it
// answered on before, which belong to a container that has ended. Names in
// [companion.NameDomain] are answered with authority. Any other name is
// refused, since a worker reaches nothing outside the blueprint.
type dnsServer struct {
	mu      sync.Mutex     // Guards packet and stream.
	packet  net.PacketConn // Datagram socket of the current container; nil before the first names.
	stream  net.Listener   // Listening stream socket of the current container; nil before the first names.
	serving sync.WaitGroup // The loops that read from the sockets.
}

// Answers the worker's DNS queries on the sockets packetFile and streamFile,
// from the names n, and stops answering on the previous sockets.
//
// The server takes over the files. Records carry ctx's log attributes.
func (ns *dnsServer) serve(ctx context.Context, n control.Names, packetFile, streamFile *os.File) error {
	packet, stream, err := socketsOf(packetFile, streamFile)
	if err != nil {
		return err
	}
	ns.mu.Lock()
	oldPacket, oldStream := ns.packet, ns.stream
	ns.packet, ns.stream = packet, stream
	ns.mu.Unlock()
	if oldPacket != nil {
		_ = oldPacket.Close()
		_ = oldStream.Close()
	}
	z := newZone(n.Addresses)
	ns.serving.Go(func() {
		catchFailure(ctx, "failed to answer a worker's DNS queries over UDP", func() {
			serveUDP(ctx, packet, z)
		})
	})
	ns.serving.Go(func() {
		catchFailure(ctx, "failed to answer a worker's DNS queries over TCP", func() {
			serveTCP(ctx, stream, z)
		})
	})
	slog.DebugContext(ctx, "names received", "names", len(n.Addresses))
	return nil
}

// Stops answering, and waits for the loops that read from the sockets.
//
// Connections in progress end on their own, when their process closes them
// or stays idle for [idleTimeout].
func (ns *dnsServer) close() {
	ns.mu.Lock()
	if ns.packet != nil {
		_ = ns.packet.Close()
		_ = ns.stream.Close()
	}
	ns.mu.Unlock()
	ns.serving.Wait()
}

// Returns the datagram socket and the listening stream socket on copies of
// packetFile and streamFile, and closes the files.
func socketsOf(packetFile, streamFile *os.File) (net.PacketConn, net.Listener, error) {
	defer packetFile.Close()
	defer streamFile.Close()
	packet, err := net.FilePacketConn(packetFile)
	if err != nil {
		return nil, nil, crex.From(crex.Explain(err)).
			Description(descServeNames).
			Reason("the datagram socket the agent sent could not be used").
			Blame(crex.BlameDeveloper).
			Err()
	}
	stream, err := net.FileListener(streamFile)
	if err != nil {
		_ = packet.Close()
		return nil, nil, crex.From(crex.Explain(err)).
			Description(descServeNames).
			Reason("the stream socket the agent sent could not be used").
			Blame(crex.BlameDeveloper).
			Err()
	}
	return packet, stream, nil
}

// Runs fn, and logs a panic in it as a failure of the program, since a
// goroutine of the DNS server has nobody to return an error to.
func catchFailure(ctx context.Context, description string, fn func()) {
	err := crex.Catch(func() error {
		fn()
		return nil
	})
	if err != nil {
		crex.LogError(ctx, crex.From(err).
			Description(description).
			Err())
	}
}

// Answers each query that arrives on the datagram socket conn, until it closes.
func serveUDP(ctx context.Context, conn net.PacketConn, z zone) {
	buf := make([]byte, maxMessageSize)
	for {
		n, addr, err := conn.ReadFrom(buf)
		if err != nil {
			return
		}
		if resp := z.answer(ctx, buf[:n]); resp != nil {
			_, _ = conn.WriteTo(resp, addr)
		}
	}
}

// Accepts each connection on the stream socket ln, and answers its queries,
// until ln closes.
func serveTCP(ctx context.Context, ln net.Listener, z zone) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		go catchFailure(ctx, "failed to answer a worker's DNS queries over TCP", func() {
			serveTCPConnection(ctx, conn, z)
		})
	}
}

// Answers the queries on the stream connection conn, each one after its two
// byte length, until the connection closes, stays idle for
// [idleTimeout], or sends something that is not a query.
func serveTCPConnection(ctx context.Context, conn net.Conn, z zone) {
	defer conn.Close()
	for {
		if err := conn.SetDeadline(time.Now().Add(idleTimeout)); err != nil {
			return
		}
		query, err := readStreamMessage(conn)
		if err != nil {
			return
		}
		resp := z.answer(ctx, query)
		if resp == nil {
			return
		}
		msg := binary.BigEndian.AppendUint16(make([]byte, 0, 2+len(resp)), uint16(len(resp)))
		if _, err := conn.Write(append(msg, resp...)); err != nil {
			return
		}
	}
}

// Reads one message from a DNS stream: its two byte length, then the message.
func readStreamMessage(r io.Reader) ([]byte, error) {
	var size [2]byte
	if _, err := io.ReadFull(r, size[:]); err != nil {
		return nil, err
	}
	msg := make([]byte, binary.BigEndian.Uint16(size[:]))
	if _, err := io.ReadFull(r, msg); err != nil {
		return nil, err
	}
	return msg, nil
}
