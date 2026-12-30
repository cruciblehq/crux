//go:build linux

package containerd

import (
	"context"
	"errors"
	"io/fs"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/cruciblehq/crux/agent/containerd/netns"
	"github.com/cruciblehq/crux/xnetip"
)

func requireNetworkRoot(t *testing.T) {
	t.Helper()
	if os.Geteuid() != 0 {
		t.Skip("creating network namespaces and links takes root")
	}
}

func resetNamespaceDir(t *testing.T, dir string) {
	t.Helper()
	if err := netns.ResetDir(dir); err != nil {
		t.Fatalf("ResetDir() = %v", err)
	}
	t.Cleanup(func() {
		if err := netns.DeleteAll(dir); err != nil {
			t.Errorf("DeleteAll() = %v", err)
		}
		if err := unix.Unmount(dir, unix.MNT_DETACH); err != nil {
			t.Errorf("Unmount() = %v", err)
		}
	})
}

func testNetworkAgent(t *testing.T) (*Agent, string) {
	t.Helper()
	a := &Agent{}
	return a, useTestInstance(t, a)
}

// Gives the agent a network namespace of its own to stand for the instance,
// so tests never change the instance's own network. Returns its path.
func useTestInstance(t *testing.T, a *Agent) string {
	t.Helper()
	dir := t.TempDir()
	instanceDir := filepath.Join(dir, "instance")
	resetNamespaceDir(t, instanceDir)
	instancePath := filepath.Join(instanceDir, "ns")
	if err := netns.Create(instancePath); err != nil {
		t.Fatalf("Create() = %v", err)
	}
	links, err := netns.Dial(instancePath)
	if err != nil {
		t.Fatalf("Dial() = %v", err)
	}
	t.Cleanup(func() {
		_ = links.Close()
	})
	netnsDir := filepath.Join(dir, netnsDirName)
	resetNamespaceDir(t, netnsDir)
	a.netnsDir = netnsDir
	a.links = links
	a.prefix = netip.MustParsePrefix("fd12:3456:789a::/48")
	return instancePath
}

func prefixesIn(t *testing.T, path string) []netip.Prefix {
	t.Helper()
	c, err := netns.Dial(path)
	if err != nil {
		t.Fatalf("Dial() = %v", err)
	}
	defer c.Close()
	prefixes, err := c.ListPrefixes()
	if err != nil {
		t.Fatalf("ListPrefixes() = %v", err)
	}
	return prefixes
}

func instancePrefixes(t *testing.T, a *Agent) []netip.Prefix {
	t.Helper()
	prefixes, err := a.links.ListPrefixes()
	if err != nil {
		t.Fatalf("ListPrefixes() = %v", err)
	}
	return prefixes
}

func joinedNetwork(t *testing.T, a *Agent, subnet netip.Prefix) network {
	t.Helper()
	n, err := a.createNetwork(context.Background())
	if err != nil {
		t.Fatalf("createNetwork() = %v", err)
	}
	if err := withLinkToInstance(xnetip.RandomAddr(subnet))(context.Background(), a, &n); err != nil {
		t.Fatalf("withLinkToInstance() = %v", err)
	}
	return n
}

func TestCreateNetwork(t *testing.T) {
	requireNetworkRoot(t)
	a, _ := testNetworkAgent(t)
	n, err := a.createNetwork(context.Background())
	if err != nil {
		t.Fatalf("createNetwork() = %v", err)
	}
	if n.link != "" || len(n.addrs) != 0 {
		t.Errorf("network = %+v, want no link and no addresses", n)
	}
	if got := prefixesIn(t, n.netns); len(got) != 0 {
		t.Errorf("container prefixes = %v, want none", got)
	}
}

func TestJoinInstance(t *testing.T) {
	requireNetworkRoot(t)
	a, _ := testNetworkAgent(t)
	subnet := netip.MustParsePrefix("fd12:3456:789a:1::/64")
	n := joinedNetwork(t, a, subnet)
	if len(n.addrs) != 1 || !subnet.Contains(n.addrs[0]) {
		t.Fatalf("addrs = %v, want one address of %v", n.addrs, subnet)
	}
	host := netip.PrefixFrom(n.addrs[0], 128)
	if got := prefixesIn(t, n.netns); !slices.Contains(got, host) {
		t.Errorf("container prefixes = %v, want %v", got, host)
	}
	if got := instancePrefixes(t, a); !slices.Contains(got, host) {
		t.Errorf("instance prefixes = %v, want a route to %v", got, host)
	}
}

func TestNetworkDelete(t *testing.T) {
	requireNetworkRoot(t)
	a, _ := testNetworkAgent(t)
	n := joinedNetwork(t, a, netip.MustParsePrefix("fd12:3456:789a:1::/64"))
	if err := n.delete(context.Background(), a.links); err != nil {
		t.Fatalf("delete() = %v", err)
	}
	if got, host := instancePrefixes(t, a), netip.PrefixFrom(n.addrs[0], 128); slices.Contains(got, host) {
		t.Errorf("instance prefixes = %v, want no route to %v", got, host)
	}
	if _, err := os.Stat(n.netns); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Stat(%s) = %v, want %v", n.netns, err, fs.ErrNotExist)
	}
}

func TestNetworkDeleteWithoutLink(t *testing.T) {
	requireNetworkRoot(t)
	a, _ := testNetworkAgent(t)
	n, err := a.createNetwork(context.Background())
	if err != nil {
		t.Fatalf("createNetwork() = %v", err)
	}
	if err := n.delete(context.Background(), a.links); err != nil {
		t.Errorf("delete() = %v, want nil", err)
	}
}
