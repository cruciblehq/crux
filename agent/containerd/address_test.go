package containerd

import (
	"errors"
	"net/netip"
	"testing"
)

func allSubnets(prefix netip.Prefix) []netip.Prefix {
	subnets := make([]netip.Prefix, 0, subnetCount)
	b := prefix.Addr().As16()
	for i := range subnetCount {
		b[6], b[7] = byte(i>>8), byte(i)
		subnets = append(subnets, netip.PrefixFrom(netip.AddrFrom16(b), subnetBits))
	}
	return subnets
}

func TestNewSubnet(t *testing.T) {
	prefix := netip.MustParsePrefix("fd12:3456:789a::/48")
	all := allSubnets(prefix)
	free := all[1234]
	taken := append(all[:1234:1234], all[1235:]...)
	s, err := newSubnet(prefix, taken)
	if err != nil {
		t.Fatalf("newSubnet() = %v", err)
	}
	if s != free {
		t.Errorf("newSubnet() = %v, want %v", s, free)
	}
}

func TestNewSubnetAllTaken(t *testing.T) {
	prefix := netip.MustParsePrefix("fd12:3456:789a::/48")
	if _, err := newSubnet(prefix, allSubnets(prefix)); !errors.Is(err, ErrBlueprint) {
		t.Errorf("newSubnet() = %v, want %v", err, ErrBlueprint)
	}
}
