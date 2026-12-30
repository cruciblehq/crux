package control

import (
	"net/netip"
	"strings"

	"github.com/cruciblehq/crux/companion"
	"github.com/cruciblehq/crux/crex"
)

// Longest label of a DNS name, in bytes (RFC 1035).
const maxLabelLength = 63

// Longest DNS name, in bytes, as it is written with dots (RFC 1035).
const maxNameLength = 253

// The names a worker resolves, which the agent sends to the worker's companion
// each time the worker's container starts.
//
// Each container has a network namespace of its own, so the agent opens the
// sockets the companion answers on in each new one, and sends them with the
// names ([Conn.SendNames]). The companion answers from these names alone,
// until the next ones arrive.
type Names struct {
	Addresses map[string]netip.Addr `codec:"addresses"` // Address of each name, by its fully qualified name in lowercase.
}

// Checks that each name is a fully qualified name in lowercase, in
// [companion.NameDomain], and that each address is an IPv6 address.
//
// Fails with [ErrInvalidNames].
func (n Names) Validate() error {
	for name, addr := range n.Addresses {
		if err := validateName(name); err != nil {
			return err
		}
		if !addr.Is6() || addr.Is4In6() {
			return crex.Newf(ErrInvalidNames, "name %q has address %v, which is not an IPv6 address", name, addr)
		}
	}
	return nil
}

// Checks that name is a fully qualified DNS name in lowercase, in [companion.NameDomain].
//
// Each label holds letters, digits, and hyphens, and neither starts nor ends
// with a hyphen. Fails with [ErrInvalidNames].
func validateName(name string) error {
	if len(name) > maxNameLength || !strings.HasSuffix(name, "."+companion.NameDomain) {
		return crex.Newf(ErrInvalidNames, "name %q is not a fully qualified name in %s", name, companion.NameDomain)
	}
	for label := range strings.SplitSeq(strings.TrimSuffix(name, "."), ".") {
		if !validLabel(label) {
			return crex.Newf(ErrInvalidNames, "name %q has label %q, which is not lowercase letters, digits, and hyphens", name, label)
		}
	}
	return nil
}

// Whether label is a DNS label in lowercase: 1 to [maxLabelLength] letters,
// digits, and hyphens, neither starting nor ending with a hyphen.
func validLabel(label string) bool {
	if label == "" || len(label) > maxLabelLength || label[0] == '-' || label[len(label)-1] == '-' {
		return false
	}
	for _, c := range label {
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
			return false
		}
	}
	return true
}
