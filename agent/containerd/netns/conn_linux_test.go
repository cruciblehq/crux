//go:build linux

package netns

import (
	"bytes"
	"net"
	"net/netip"
	"path/filepath"
	"slices"
	"testing"

	"golang.org/x/sys/unix"
)

func newNamespace(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := ResetDir(dir); err != nil {
		t.Fatalf("ResetDir() = %v", err)
	}
	path := filepath.Join(dir, "ns")
	if err := Create(path); err != nil {
		t.Fatalf("Create() = %v", err)
	}
	t.Cleanup(func() {
		if err := Delete(path); err != nil {
			t.Errorf("Delete() = %v", err)
		}
		if err := unix.Unmount(dir, unix.MNT_DETACH); err != nil {
			t.Errorf("Unmount() = %v", err)
		}
	})
	return path
}

func dial(t *testing.T, path string) *Conn {
	t.Helper()
	c, err := Dial(path)
	if err != nil {
		t.Fatalf("Dial() = %v", err)
	}
	t.Cleanup(func() {
		if err := c.Close(); err != nil {
			t.Errorf("Close() = %v", err)
		}
	})
	return c
}

func vethPair(t *testing.T) (*Conn, *Conn) {
	t.Helper()
	a := dial(t, newNamespace(t))
	peerPath := newNamespace(t)
	if err := a.AddVeth("a0", "b0", peerPath); err != nil {
		t.Fatalf("AddVeth() = %v", err)
	}
	b := dial(t, peerPath)
	return a, b
}

func listPrefixes(t *testing.T, c *Conn) []netip.Prefix {
	t.Helper()
	prefixes, err := c.ListPrefixes()
	if err != nil {
		t.Fatalf("ListPrefixes() = %v", err)
	}
	return prefixes
}

func TestAddVeth(t *testing.T) {
	requireRoot(t)
	a, b := vethPair(t)
	if err := a.SetUp("a0"); err != nil {
		t.Errorf("SetUp(a0) = %v", err)
	}
	if err := b.SetUp("b0"); err != nil {
		t.Errorf("SetUp(b0) = %v", err)
	}
}

func TestAddAddress(t *testing.T) {
	requireRoot(t)
	a, _ := vethPair(t)
	addr := netip.MustParsePrefix("fd00::1/128")
	if err := a.AddAddress("a0", addr); err != nil {
		t.Fatalf("AddAddress() = %v", err)
	}
	if got := listPrefixes(t, a); !slices.Contains(got, addr) {
		t.Errorf("ListPrefixes() = %v, want it to hold %v", got, addr)
	}
}

func TestAddAddressMissingLink(t *testing.T) {
	requireRoot(t)
	a := dial(t, newNamespace(t))
	if err := a.AddAddress("missing", netip.MustParsePrefix("fd00::1/128")); err == nil {
		t.Error("AddAddress() = nil, want an error")
	}
}

func TestAddRoute(t *testing.T) {
	requireRoot(t)
	a, _ := vethPair(t)
	if err := a.SetUp("a0"); err != nil {
		t.Fatalf("SetUp() = %v", err)
	}
	dst := netip.MustParsePrefix("fd00::2/128")
	if err := a.AddRoute("a0", dst, netip.Addr{}); err != nil {
		t.Fatalf("AddRoute() = %v", err)
	}
	if got := listPrefixes(t, a); !slices.Contains(got, dst) {
		t.Errorf("ListPrefixes() = %v, want it to hold %v", got, dst)
	}
}

func TestAddRouteVia(t *testing.T) {
	requireRoot(t)
	_, b := vethPair(t)
	if err := b.SetUp("b0"); err != nil {
		t.Fatalf("SetUp() = %v", err)
	}
	every := netip.PrefixFrom(netip.IPv6Unspecified(), 0)
	if err := b.AddRoute("b0", every, netip.MustParseAddr("fe80::1")); err != nil {
		t.Fatalf("AddRoute() = %v", err)
	}
	if got := listPrefixes(t, b); slices.Contains(got, every) {
		t.Errorf("ListPrefixes() = %v, want no default route", got)
	}
}

func TestHardwareAddr(t *testing.T) {
	requireRoot(t)
	a, _ := vethPair(t)
	mac, err := a.HardwareAddr("a0")
	if err != nil {
		t.Fatalf("HardwareAddr() = %v", err)
	}
	if len(mac) != 6 {
		t.Errorf("HardwareAddr() = %v, want 6 bytes", mac)
	}
}

func TestHardwareAddrMissingLink(t *testing.T) {
	requireRoot(t)
	a := dial(t, newNamespace(t))
	if _, err := a.HardwareAddr("missing"); err == nil {
		t.Error("HardwareAddr() = nil, want an error")
	}
}

func TestAddNeighbor(t *testing.T) {
	requireRoot(t)
	a, b := vethPair(t)
	mac, err := b.HardwareAddr("b0")
	if err != nil {
		t.Fatalf("HardwareAddr() = %v", err)
	}
	addr := netip.MustParseAddr("fd00::2")
	if err := a.AddNeighbor("a0", addr, mac); err != nil {
		t.Fatalf("AddNeighbor() = %v", err)
	}
	neighbors, err := a.c.Neigh.List()
	if err != nil {
		t.Fatalf("Neigh.List() = %v", err)
	}
	for _, n := range neighbors {
		if n.Attributes != nil && n.Attributes.Address.Equal(net.IP(addr.AsSlice())) {
			if n.State != unix.NUD_PERMANENT || !bytes.Equal(n.Attributes.LLAddress, mac) {
				t.Errorf("neighbor %s = state %#x at %v, want permanent at %v", addr, n.State, n.Attributes.LLAddress, mac)
			}
			return
		}
	}
	t.Errorf("neighbors = %v, want one for %s", neighbors, addr)
}

func TestAddNeighborMissingLink(t *testing.T) {
	requireRoot(t)
	a := dial(t, newNamespace(t))
	mac := net.HardwareAddr{0x02, 0, 0, 0, 0, 1}
	if err := a.AddNeighbor("missing", netip.MustParseAddr("fd00::2"), mac); err == nil {
		t.Error("AddNeighbor() = nil, want an error")
	}
}

func TestDeleteLink(t *testing.T) {
	requireRoot(t)
	a, b := vethPair(t)
	if err := a.DeleteLink("a0"); err != nil {
		t.Fatalf("DeleteLink() = %v", err)
	}
	if err := b.SetUp("b0"); err == nil {
		t.Error("SetUp(b0) = nil, want an error, since the peer is gone")
	}
}

func TestDialMissing(t *testing.T) {
	if _, err := Dial(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Error("Dial() = nil, want an error")
	}
}

func TestDialCurrent(t *testing.T) {
	requireRoot(t)
	var prefixes []netip.Prefix
	inNamespace(t, newNamespace(t), func() error {
		c, err := DialCurrent()
		if err != nil {
			return err
		}
		defer c.Close()
		prefixes, err = c.ListPrefixes()
		return err
	})
	// A new namespace's only link is loopback, which is down and has no routes.
	if len(prefixes) != 0 {
		t.Errorf("ListPrefixes() = %v, want none in a new namespace", prefixes)
	}
}
