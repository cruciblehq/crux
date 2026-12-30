//go:build linux

package netns

import (
	"errors"
	"net"
	"net/netip"
	"strconv"
	"testing"
	"time"

	"github.com/google/nftables"
	"golang.org/x/sys/unix"

	"github.com/cruciblehq/crux/manifest"
)

// Longest wait for a connection the firewall drops.
const droppedDialTimeout = 2 * time.Second

func firewallIn(t *testing.T, path string) *nftables.Conn {
	t.Helper()
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatalf("Open(%s) = %v", path, err)
	}
	t.Cleanup(func() {
		unix.Close(fd)
	})
	c, err := nftables.New(nftables.WithNetNSFd(fd))
	if err != nil {
		t.Fatalf("New() = %v", err)
	}
	return c
}

func joinTestContainer(t *testing.T, instancePath string, addr netip.Addr) (string, string) {
	t.Helper()
	path := newNamespace(t)
	link, err := dial(t, instancePath).AddLinkToNamespace(path, []netip.Addr{addr})
	if err != nil {
		t.Fatalf("AddLinkToNamespace() = %v", err)
	}
	return path, link
}

func listenIn(t *testing.T, path string) net.Listener {
	t.Helper()
	var ln net.Listener
	inNamespace(t, path, func() error {
		var err error
		ln, err = net.Listen("tcp6", "[::]:0")
		return err
	})
	t.Cleanup(func() {
		_ = ln.Close()
	})
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			_ = conn.Close()
		}
	}()
	return ln
}

func dialFrom(t *testing.T, path string, addr netip.Addr, port int) error {
	t.Helper()
	var dialErr error
	inNamespace(t, path, func() error {
		conn, err := net.DialTimeout("tcp6", net.JoinHostPort(addr.String(), strconv.Itoa(port)), droppedDialTimeout)
		if err == nil {
			_ = conn.Close()
		}
		dialErr = err
		return nil
	})
	return dialErr
}

func endpointTest(t *testing.T) (string, string, netip.Addr, Endpoint) {
	t.Helper()
	instancePath := newNamespace(t)
	inNamespace(t, instancePath, EnableForwarding)
	clientAddr := netip.MustParseAddr("fd12:3456:789a:1::2")
	memberAddr := netip.MustParseAddr("fd12:3456:789a:1::3")
	clientPath, clientLink := joinTestContainer(t, instancePath, clientAddr)
	memberPath, _ := joinTestContainer(t, instancePath, memberAddr)
	ln := listenIn(t, memberPath)
	e := Endpoint{
		Addr: netip.MustParseAddr("fd12:3456:789a:ffff::1"),
		Port: manifest.Port{
			Number:   uint16(ln.Addr().(*net.TCPAddr).Port),
			Protocol: manifest.ProtocolTCP,
		},
		Members: []netip.Addr{memberAddr},
		Clients: []Client{{Link: clientLink, Addrs: []netip.Addr{clientAddr}}},
	}
	return instancePath, clientPath, memberAddr, e
}

func TestApplyFirewallBaseline(t *testing.T) {
	requireRoot(t)
	c := firewallIn(t, newNamespace(t))
	for range 2 {
		if err := applyFirewall(c, nil); err != nil {
			t.Fatalf("applyFirewall() = %v", err)
		}
	}
	chains, err := c.ListChainsOfTableFamily(nftables.TableFamilyINet)
	if err != nil {
		t.Fatalf("ListChainsOfTableFamily() = %v", err)
	}
	want := map[string]int{"input": 1, "output": 1, "forward": 0, "prerouting": 0}
	for _, ch := range chains {
		if ch.Table.Name != firewallTable {
			continue
		}
		rules, err := c.GetRules(ch.Table, ch)
		if err != nil {
			t.Fatalf("GetRules(%s) = %v", ch.Name, err)
		}
		if len(rules) != want[ch.Name] {
			t.Errorf("chain %s has %d rules, want %d", ch.Name, len(rules), want[ch.Name])
		}
		delete(want, ch.Name)
	}
	if len(want) != 0 {
		t.Errorf("chains missing from table %s: %v", firewallTable, want)
	}
}

func TestBaselineFirewallClosesTheInstance(t *testing.T) {
	requireRoot(t)
	instancePath := newNamespace(t)
	containerPath, _ := joinTestContainer(t, instancePath, netip.MustParseAddr("fd12:3456:789a:1::2"))
	port := listenIn(t, instancePath).Addr().(*net.TCPAddr).Port
	gateway := gatewayAddr.WithZone(containerLinkName)
	if err := dialFrom(t, containerPath, gateway, port); err != nil {
		t.Fatalf("dial before the firewall = %v, want a connection", err)
	}
	if err := applyFirewall(firewallIn(t, instancePath), nil); err != nil {
		t.Fatalf("applyFirewall() = %v", err)
	}
	if err := dialFrom(t, containerPath, gateway, port); err == nil {
		t.Error("dial after the firewall = nil, want it dropped")
	}
}

func TestFirewallPassesClientToMember(t *testing.T) {
	requireRoot(t)
	instancePath, clientPath, _, e := endpointTest(t)
	if err := applyFirewall(firewallIn(t, instancePath), []Endpoint{e}); err != nil {
		t.Fatalf("applyFirewall() = %v", err)
	}
	if err := dialFrom(t, clientPath, e.Addr, int(e.Port.Number)); err != nil {
		t.Errorf("dial to the endpoint = %v, want a connection", err)
	}
}

func TestFirewallRefusesOtherContainer(t *testing.T) {
	requireRoot(t)
	instancePath, _, _, e := endpointTest(t)
	otherPath, _ := joinTestContainer(t, instancePath, netip.MustParseAddr("fd12:3456:789a:1::4"))
	if err := applyFirewall(firewallIn(t, instancePath), []Endpoint{e}); err != nil {
		t.Fatalf("applyFirewall() = %v", err)
	}
	if err := dialFrom(t, otherPath, e.Addr, int(e.Port.Number)); err == nil {
		t.Error("dial from a container that is not a client = nil, want it refused")
	}
}

func TestFirewallRefusesMemberAddress(t *testing.T) {
	requireRoot(t)
	instancePath, clientPath, memberAddr, e := endpointTest(t)
	if err := applyFirewall(firewallIn(t, instancePath), []Endpoint{e}); err != nil {
		t.Fatalf("applyFirewall() = %v", err)
	}
	if err := dialFrom(t, clientPath, memberAddr, int(e.Port.Number)); err == nil {
		t.Error("dial to the member's own address = nil, want it refused")
	}
}

func TestFirewallRefusesEndpointWithoutMembers(t *testing.T) {
	requireRoot(t)
	instancePath, clientPath, _, e := endpointTest(t)
	e.Members = nil
	if err := applyFirewall(firewallIn(t, instancePath), []Endpoint{e}); err != nil {
		t.Fatalf("applyFirewall() = %v", err)
	}
	if err := dialFrom(t, clientPath, e.Addr, int(e.Port.Number)); err == nil {
		t.Error("dial to an endpoint without members = nil, want it refused")
	}
}

func TestWriteFirewallRefusesInvalidEndpoint(t *testing.T) {
	if err := WriteFirewall([]Endpoint{{}}); !errors.Is(err, ErrInvalidEndpoint) {
		t.Errorf("WriteFirewall() = %v, want %v", err, ErrInvalidEndpoint)
	}
}

func TestWriteFirewall(t *testing.T) {
	requireRoot(t)
	instancePath, clientPath, _, e := endpointTest(t)
	inNamespace(t, instancePath, func() error {
		return WriteFirewall([]Endpoint{e})
	})
	if err := dialFrom(t, clientPath, e.Addr, int(e.Port.Number)); err != nil {
		t.Errorf("dial to the endpoint = %v, want a connection", err)
	}
}

func TestResetFirewall(t *testing.T) {
	requireRoot(t)
	instancePath, clientPath, _, e := endpointTest(t)
	inNamespace(t, instancePath, func() error {
		return WriteFirewall([]Endpoint{e})
	})
	inNamespace(t, instancePath, ResetFirewall)
	if err := dialFrom(t, clientPath, e.Addr, int(e.Port.Number)); err == nil {
		t.Error("dial after ResetFirewall = nil, want it dropped")
	}
}
