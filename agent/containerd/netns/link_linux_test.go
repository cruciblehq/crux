//go:build linux

package netns

import (
	"errors"
	"net/netip"
	"slices"
	"strings"
	"testing"
)

func TestRandomLinkName(t *testing.T) {
	name := randomLinkName()
	if len(name) != maxLinkNameLen || !strings.HasPrefix(name, LinkNamePrefix) {
		t.Errorf("randomLinkName() = %q, want %d characters starting with %q", name, maxLinkNameLen, LinkNamePrefix)
	}
	if randomLinkName() == name {
		t.Errorf("randomLinkName() = %q twice, want different names", name)
	}
}

func TestAddLinkToNamespace(t *testing.T) {
	requireRoot(t)
	instance := dial(t, newNamespace(t))
	path := newNamespace(t)
	addr := netip.MustParseAddr("fd12:3456:789a:1::2")
	link, err := instance.AddLinkToNamespace(path, []netip.Addr{addr})
	if err != nil {
		t.Fatalf("AddLinkToNamespace() = %v", err)
	}
	if !strings.HasPrefix(link, LinkNamePrefix) {
		t.Errorf("link = %q, want a name starting with %q", link, LinkNamePrefix)
	}
	host := netip.PrefixFrom(addr, 128)
	got := listPrefixes(t, instance)
	if !slices.Contains(got, host) {
		t.Errorf("instance prefixes = %v, want a route to %v", got, host)
	}
	if gateway := netip.PrefixFrom(gatewayAddr, linkLocalBits); !slices.Contains(got, gateway) {
		t.Errorf("instance prefixes = %v, want %v", got, gateway)
	}
	if got := listPrefixes(t, dial(t, path)); !slices.Contains(got, host) {
		t.Errorf("container prefixes = %v, want %v", got, host)
	}
}

func TestAddLinkToNamespaceInvalidAddress(t *testing.T) {
	requireRoot(t)
	instance := dial(t, newNamespace(t))
	_, err := instance.AddLinkToNamespace(newNamespace(t), []netip.Addr{netip.MustParseAddr("10.0.0.2")})
	if !errors.Is(err, ErrInvalidAddress) {
		t.Errorf("AddLinkToNamespace() = %v, want %v", err, ErrInvalidAddress)
	}
}
