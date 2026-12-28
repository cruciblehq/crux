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
		if err := netns.RemoveAll(dir); err != nil {
			t.Errorf("RemoveAll() = %v", err)
		}
		if err := unix.Unmount(dir, unix.MNT_DETACH); err != nil {
			t.Errorf("Unmount() = %v", err)
		}
	})
}

func testNetworkAgent(t *testing.T) (*Agent, string) {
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
	return &Agent{
		netnsDir: netnsDir,
		links:    links,
		prefix:   netip.MustParsePrefix("fd12:3456:789a::/48"),
	}, instancePath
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

func TestCreateNetwork(t *testing.T) {
	requireNetworkRoot(t)
	a, _ := testNetworkAgent(t)
	subnet := netip.MustParsePrefix("fd12:3456:789a:1::/64")
	n, err := a.createNetwork(context.Background(), subnet)
	if err != nil {
		t.Fatalf("createNetwork() = %v", err)
	}
	if len(n.addrs) != 1 || !subnet.Contains(n.addrs[0]) {
		t.Fatalf("addrs = %v, want one address of %v", n.addrs, subnet)
	}
	host := netip.PrefixFrom(n.addrs[0], 128)
	if got := prefixesIn(t, n.netns); !slices.Contains(got, host) {
		t.Errorf("container prefixes = %v, want %v", got, host)
	}
	got := instancePrefixes(t, a)
	if !slices.Contains(got, host) {
		t.Errorf("instance prefixes = %v, want a route to %v", got, host)
	}
	if gateway := netip.PrefixFrom(gatewayAddr, linkLocalBits); !slices.Contains(got, gateway) {
		t.Errorf("instance prefixes = %v, want %v", got, gateway)
	}
}

func TestRemoveNetwork(t *testing.T) {
	requireNetworkRoot(t)
	a, _ := testNetworkAgent(t)
	n, err := a.createNetwork(context.Background(), netip.MustParsePrefix("fd12:3456:789a:1::/64"))
	if err != nil {
		t.Fatalf("createNetwork() = %v", err)
	}
	if err := a.removeNetwork(context.Background(), n); err != nil {
		t.Fatalf("removeNetwork() = %v", err)
	}
	if got, host := instancePrefixes(t, a), netip.PrefixFrom(n.addrs[0], 128); slices.Contains(got, host) {
		t.Errorf("instance prefixes = %v, want no route to %v", got, host)
	}
	if _, err := os.Stat(n.netns); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Stat(%s) = %v, want %v", n.netns, err, fs.ErrNotExist)
	}
}
