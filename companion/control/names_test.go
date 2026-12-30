package control

import (
	"errors"
	"net/netip"
	"strings"
	"testing"
)

func TestNamesValidate(t *testing.T) {
	n := Names{Addresses: map[string]netip.Addr{
		"sql.db.internal.":     netip.MustParseAddr("fd12::1"),
		"http.api-2.internal.": netip.MustParseAddr("fd12::2"),
	}}
	if err := n.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestNamesValidate_Invalid(t *testing.T) {
	cases := map[string]netip.Addr{
		"sql.db.example.com.":                     netip.MustParseAddr("fd12::1"),
		"sql.db.internal":                         netip.MustParseAddr("fd12::1"),
		"SQL.db.internal.":                        netip.MustParseAddr("fd12::1"),
		"-sql.db.internal.":                       netip.MustParseAddr("fd12::1"),
		"sql..internal.":                          netip.MustParseAddr("fd12::1"),
		strings.Repeat("a", 64) + ".db.internal.": netip.MustParseAddr("fd12::1"),
		"sql.db.internal.x":                       netip.MustParseAddr("fd12::1"),
		"v4.db.internal.":                         netip.MustParseAddr("192.0.2.1"),
		"mapped.db.internal.":                     netip.MustParseAddr("::ffff:192.0.2.1"),
	}
	for name, addr := range cases {
		n := Names{Addresses: map[string]netip.Addr{name: addr}}
		if err := n.Validate(); !errors.Is(err, ErrInvalidNames) {
			t.Errorf("Validate(%q, %v) = %v, want %v", name, addr, err, ErrInvalidNames)
		}
	}
}
