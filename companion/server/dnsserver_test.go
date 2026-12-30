package server

import (
	"context"
	"encoding/binary"
	"net"
	"net/netip"
	"os"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"

	"github.com/cruciblehq/crux/companion/control"
)

func nameSockets(t *testing.T) (*os.File, *os.File, net.Addr, net.Addr) {
	t.Helper()
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ln, err := net.ListenTCP("tcp", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	packet, err := conn.File()
	if err != nil {
		t.Fatal(err)
	}
	stream, err := ln.File()
	if err != nil {
		t.Fatal(err)
	}
	return packet, stream, conn.LocalAddr(), ln.Addr()
}

func serveTestNames(t *testing.T) (*dnsServer, net.Addr, net.Addr) {
	t.Helper()
	ns := &dnsServer{}
	t.Cleanup(ns.close)
	packet, stream, udpAddr, tcpAddr := nameSockets(t)
	names := control.Names{
		Addresses: map[string]netip.Addr{
			"sql.db.internal.": testAddr,
		},
	}
	if err := ns.serve(context.Background(), names, packet, stream); err != nil {
		t.Fatal(err)
	}
	return ns, udpAddr, tcpAddr
}

func aaaaQuery(t *testing.T) []byte {
	t.Helper()
	return newQuery(t, dnsmessage.Header{ID: 9}, question("sql.db.internal.", dnsmessage.TypeAAAA))
}

func TestDNSServerServe_UDP(t *testing.T) {
	_, udpAddr, _ := serveTestNames(t)
	conn, err := net.Dial("udp", udpAddr.String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Write(aaaaQuery(t)); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, maxMessageSize)
	n, err := conn.Read(buf)
	if err != nil {
		t.Fatal(err)
	}
	checkAddress(t, parseResponse(t, buf[:n]))
}

func TestDNSServerServe_TCP(t *testing.T) {
	_, _, tcpAddr := serveTestNames(t)
	conn, err := net.Dial("tcp", tcpAddr.String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	query := aaaaQuery(t)
	msg := binary.BigEndian.AppendUint16(nil, uint16(len(query)))
	if _, err := conn.Write(append(msg, query...)); err != nil {
		t.Fatal(err)
	}
	resp, err := readStreamMessage(conn)
	if err != nil {
		t.Fatal(err)
	}
	checkAddress(t, parseResponse(t, resp))
}

func TestDNSServerServe_ClosesPreviousSockets(t *testing.T) {
	ns, _, tcpAddr := serveTestNames(t)
	packet, stream, _, _ := nameSockets(t)
	if err := ns.serve(context.Background(), control.Names{}, packet, stream); err != nil {
		t.Fatal(err)
	}
	if conn, err := net.Dial("tcp", tcpAddr.String()); err == nil {
		conn.Close()
		t.Error("Dial() of the previous socket succeeded, want it refused")
	}
}
