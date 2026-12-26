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

func TestRandomInstancePrefix(t *testing.T) {
	p := randomInstancePrefix()
	ula := netip.MustParsePrefix("fd00::/8")
	if p.Bits() != instancePrefixBits || !ula.Contains(p.Addr()) || p.Masked() != p {
		t.Errorf("randomInstancePrefix() = %v, want a unique local /48", p)
	}
}

func TestHoldsAny(t *testing.T) {
	p := netip.MustParsePrefix("fd12:3456:789a::/48")
	cases := []struct {
		taken string
		want  bool
	}{
		{"fd12:3456:789a:1::/64", true},
		{"fd12:3456:789a::5/128", true},
		{"fd12:3456:789a::/48", true},
		{"fd00::/8", false},
		{"::/0", false},
		{"fd12:3456:789b::/48", false},
		{"10.0.0.0/8", false},
	}
	for _, c := range cases {
		if got := holdsAny(p, []netip.Prefix{netip.MustParsePrefix(c.taken)}); got != c.want {
			t.Errorf("holdsAny(%v, %s) = %v, want %v", p, c.taken, got, c.want)
		}
	}
}

func TestRandomSubnet(t *testing.T) {
	prefix := netip.MustParsePrefix("fd12:3456:789a::/48")
	s := randomSubnet(prefix)
	if s.Bits() != subnetBits || !prefix.Contains(s.Addr()) || s.Masked() != s {
		t.Errorf("randomSubnet() = %v, want a /64 of %v", s, prefix)
	}
}

func TestRandomAddr(t *testing.T) {
	subnet := netip.MustParsePrefix("fd12:3456:789a:1::/64")
	if a := randomAddr(subnet); !subnet.Contains(a) {
		t.Errorf("randomAddr() = %v, want an address of %v", a, subnet)
	}
}
