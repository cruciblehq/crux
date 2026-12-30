package xnetip

import (
	"net/netip"
	"testing"
)

func TestRandomUniqueLocal(t *testing.T) {
	p := RandomUniqueLocal()
	ula := netip.MustParsePrefix("fd00::/8")
	if p.Bits() != 48 || !ula.Contains(p.Addr()) || p.Masked() != p {
		t.Errorf("RandomUniqueLocal() = %v, want a unique local /48", p)
	}
}

func TestRandomPrefix(t *testing.T) {
	parent := netip.MustParsePrefix("fd12:3456:789a::/48")
	p := RandomPrefix(parent, 64)
	if p.Bits() != 64 || !parent.Contains(p.Addr()) || p.Masked() != p {
		t.Errorf("RandomPrefix() = %v, want a /64 of %v", p, parent)
	}
}

func TestRandomPrefix_UnalignedBits(t *testing.T) {
	parent := netip.MustParsePrefix("10.0.0.0/12")
	p := RandomPrefix(parent, 21)
	if p.Bits() != 21 || !parent.Contains(p.Addr()) || p.Masked() != p {
		t.Errorf("RandomPrefix() = %v, want a /21 of %v", p, parent)
	}
}

func TestRandomPrefix_OutOfRange(t *testing.T) {
	parent := netip.MustParsePrefix("fd12:3456:789a::/48")
	for _, bits := range []int{32, 129} {
		if p := RandomPrefix(parent, bits); p.IsValid() {
			t.Errorf("RandomPrefix(%d) = %v, want the zero Prefix", bits, p)
		}
	}
	if p := RandomPrefix(netip.Prefix{}, 64); p.IsValid() {
		t.Errorf("RandomPrefix() of the zero Prefix = %v, want the zero Prefix", p)
	}
}

func TestRandomAddr(t *testing.T) {
	subnet := netip.MustParsePrefix("fd12:3456:789a:1::/64")
	if a := RandomAddr(subnet); !subnet.Contains(a) {
		t.Errorf("RandomAddr() = %v, want an address of %v", a, subnet)
	}
}

func TestRandomAddr_Invalid(t *testing.T) {
	if a := RandomAddr(netip.Prefix{}); a.IsValid() {
		t.Errorf("RandomAddr() = %v, want the zero Addr", a)
	}
}

func TestContainsAny(t *testing.T) {
	p := netip.MustParsePrefix("fd12:3456:789a::/48")
	cases := []struct {
		other string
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
		if got := ContainsAny(p, []netip.Prefix{netip.MustParsePrefix(c.other)}); got != c.want {
			t.Errorf("ContainsAny(%v, %s) = %v, want %v", p, c.other, got, c.want)
		}
	}
}
