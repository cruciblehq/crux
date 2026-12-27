//go:build linux

package containerd

import (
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
	var err error
	inNamespace(t, path, func() {
		addr := net.JoinHostPort(gatewayAddr.WithZone(containerLinkName).String(), strconv.Itoa(port))
		var conn net.Conn
		conn, err = net.DialTimeout("tcp6", addr, droppedDialTimeout)
		if err == nil {
			_ = conn.Close()
		}
	})
	return err
}

func TestApplyBaselineFirewall(t *testing.T) {
	requireNetworkRoot(t)
	dir := t.TempDir()
	resetNamespaceDir(t, dir)
	path := filepath.Join(dir, "ns")
	if err := netns.Create(path); err != nil {
		t.Fatalf("Create() = %v", err)
	}
	c := firewallIn(t, path)
	for range 2 {
		if err := applyBaselineFirewall(c); err != nil {
			t.Fatalf("applyBaselineFirewall() = %v", err)
		}
	}
	chains, err := c.ListChainsOfTableFamily(nftables.TableFamilyINet)
	if err != nil {
		t.Fatalf("ListChainsOfTableFamily() = %v", err)
	}
	want := map[string]int{"input": 1, "output": 1, "forward": 2}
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
	n, err := a.createNetwork(netip.MustParsePrefix("fd12:3456:789a:1::/64"))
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
	if err := applyBaselineFirewall(firewallIn(t, instancePath)); err != nil {
		t.Fatalf("applyBaselineFirewall() = %v", err)
	}
	if err := dialGatewayFrom(t, n.netns, port); err == nil {
		t.Error("dial after the firewall = nil, want it dropped")
	}
}
