//go:build linux

package containerd

import (
	"context"
	"net"
	"net/netip"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"

	"github.com/google/nftables"
	"golang.org/x/sys/unix"

	"github.com/cruciblehq/crux/agent/containerd/netns"
	"github.com/cruciblehq/crux/manifest"
)

// Longest wait for a connection the firewall drops.
const droppedDialTimeout = 2 * time.Second

func inNamespace(t *testing.T, path string, fn func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		runtime.LockOSThread()
		own, err := unix.Open("/proc/thread-self/ns/net", unix.O_RDONLY|unix.O_CLOEXEC, 0)
		if err != nil {
			t.Errorf("Open() = %v", err)
			return
		}
		defer unix.Close(own)
		fd, err := unix.Open(path, unix.O_RDONLY|unix.O_CLOEXEC, 0)
		if err != nil {
			t.Errorf("Open(%s) = %v", path, err)
			return
		}
		defer unix.Close(fd)
		if err := unix.Setns(fd, unix.CLONE_NEWNET); err != nil {
			t.Errorf("Setns() = %v", err)
			return
		}
		fn()
		if err := unix.Setns(own, unix.CLONE_NEWNET); err == nil {
			runtime.UnlockOSThread()
		}
	}()
	<-done
}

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

func listenIn(t *testing.T, path string) net.Listener {
	t.Helper()
	var ln net.Listener
	inNamespace(t, path, func() {
		var err error
		ln, err = net.Listen("tcp6", "[::]:0")
		if err != nil {
			t.Errorf("Listen() = %v", err)
		}
	})
	if ln == nil {
		t.FailNow()
	}
	t.Cleanup(func() {
		_ = ln.Close()
	})
	return ln
}

func dialGatewayFrom(t *testing.T, path string, port int) error {
	t.Helper()
	return dialFrom(t, path, gatewayAddr.WithZone(containerLinkName), port)
}

func dialFrom(t *testing.T, path string, addr netip.Addr, port int) error {
	t.Helper()
	var err error
	inNamespace(t, path, func() {
		var conn net.Conn
		conn, err = net.DialTimeout("tcp6", net.JoinHostPort(addr.String(), strconv.Itoa(port)), droppedDialTimeout)
		if err == nil {
			_ = conn.Close()
		}
	})
	return err
}

func acceptAll(ln net.Listener) {
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			_ = conn.Close()
		}
	}()
}

func testNetwork(t *testing.T, a *Agent) network {
	t.Helper()
	n, err := a.createNetwork(context.Background(), netip.MustParsePrefix("fd12:3456:789a:1::/64"))
	if err != nil {
		t.Fatalf("createNetwork() = %v", err)
	}
	return n
}

func forwardingAgent(t *testing.T) (*Agent, string) {
	t.Helper()
	a, instancePath := testNetworkAgent(t)
	inNamespace(t, instancePath, func() {
		if err := netns.EnableForwarding(); err != nil {
			t.Errorf("EnableForwarding() = %v", err)
		}
	})
	return a, instancePath
}

func TestApplyFirewallBaseline(t *testing.T) {
	requireNetworkRoot(t)
	dir := t.TempDir()
	resetNamespaceDir(t, dir)
	path := filepath.Join(dir, "ns")
	if err := netns.Create(path); err != nil {
		t.Fatalf("Create() = %v", err)
	}
	c := firewallIn(t, path)
	for range 2 {
		if err := applyFirewall(c, nil); err != nil {
			t.Fatalf("applyFirewall() = %v", err)
		}
	}
	chains, err := c.ListChainsOfTableFamily(nftables.TableFamilyINet)
	if err != nil {
		t.Fatalf("ListChainsOfTableFamily() = %v", err)
	}
	want := map[string]int{"input": 1, "output": 2, "forward": 3, "prerouting": 0}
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
	requireNetworkRoot(t)
	a, instancePath := testNetworkAgent(t)
	n, err := a.createNetwork(context.Background(), netip.MustParsePrefix("fd12:3456:789a:1::/64"))
	if err != nil {
		t.Fatalf("createNetwork() = %v", err)
	}
	ln := listenIn(t, instancePath)
	port := ln.Addr().(*net.TCPAddr).Port
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			_ = conn.Close()
		}
	}()
	if err := dialGatewayFrom(t, n.netns, port); err != nil {
		t.Fatalf("dial before the firewall = %v, want a connection", err)
	}
	if err := applyFirewall(firewallIn(t, instancePath), nil); err != nil {
		t.Fatalf("applyFirewall() = %v", err)
	}
	if err := dialGatewayFrom(t, n.netns, port); err == nil {
		t.Error("dial after the firewall = nil, want it dropped")
	}
}

func endpointTest(t *testing.T) (*Agent, string, network, network, endpointRule) {
	t.Helper()
	a, instancePath := forwardingAgent(t)
	client := testNetwork(t, a)
	member := testNetwork(t, a)
	ln := listenIn(t, member.netns)
	acceptAll(ln)
	rule := endpointRule{
		addr: netip.MustParseAddr("fd12:3456:789a:ffff::1"),
		port: manifest.Port{
			Number:   uint16(ln.Addr().(*net.TCPAddr).Port),
			Protocol: manifest.ProtocolTCP,
		},
		members: member.addrs,
		clients: []network{client},
	}
	return a, instancePath, client, member, rule
}

func TestFirewallPassesClientToMember(t *testing.T) {
	requireNetworkRoot(t)
	_, instancePath, client, _, rule := endpointTest(t)
	if err := applyFirewall(firewallIn(t, instancePath), []endpointRule{rule}); err != nil {
		t.Fatalf("applyFirewall() = %v", err)
	}
	if err := dialFrom(t, client.netns, rule.addr, int(rule.port.Number)); err != nil {
		t.Errorf("dial to the endpoint = %v, want a connection", err)
	}
}

func TestFirewallRefusesOtherContainer(t *testing.T) {
	requireNetworkRoot(t)
	a, instancePath, _, _, rule := endpointTest(t)
	other := testNetwork(t, a)
	if err := applyFirewall(firewallIn(t, instancePath), []endpointRule{rule}); err != nil {
		t.Fatalf("applyFirewall() = %v", err)
	}
	if err := dialFrom(t, other.netns, rule.addr, int(rule.port.Number)); err == nil {
		t.Error("dial from a container that is not a client = nil, want it refused")
	}
}

func TestFirewallRefusesMemberAddress(t *testing.T) {
	requireNetworkRoot(t)
	_, instancePath, client, member, rule := endpointTest(t)
	if err := applyFirewall(firewallIn(t, instancePath), []endpointRule{rule}); err != nil {
		t.Fatalf("applyFirewall() = %v", err)
	}
	if err := dialFrom(t, client.netns, member.addrs[0], int(rule.port.Number)); err == nil {
		t.Error("dial to the member's own address = nil, want it refused")
	}
}

func TestFirewallRefusesEndpointWithoutMembers(t *testing.T) {
	requireNetworkRoot(t)
	_, instancePath, client, _, rule := endpointTest(t)
	rule.members = nil
	if err := applyFirewall(firewallIn(t, instancePath), []endpointRule{rule}); err != nil {
		t.Fatalf("applyFirewall() = %v", err)
	}
	if err := dialFrom(t, client.netns, rule.addr, int(rule.port.Number)); err == nil {
		t.Error("dial to an endpoint without members = nil, want it refused")
	}
}
