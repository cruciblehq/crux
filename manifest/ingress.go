package manifest

import (
	"maps"
	"slices"

	"github.com/cruciblehq/crux/crex"
)

// The ports a service accepts connections on, by name.
type Ingress map[string]Port

// Validates the ingress.
//
// Each name must be an ID, each port must be valid, and no two ports may have
// the same number and protocol, since one port cannot serve two purposes.
func (i Ingress) Validate() error {
	names := make(map[Port]string, len(i))
	for _, name := range slices.Sorted(maps.Keys(i)) {
		if !IsID(name) {
			return crex.Newf(ErrInvalidIngress, "port name %q is not %s", name, IDRule)
		}
		p := i[name]
		if err := p.Validate(); err != nil {
			return crex.AtName(crex.Wrap(ErrInvalidIngress, err), "port", name)
		}
		if other, ok := names[p]; ok {
			return crex.Newf(ErrInvalidIngress, "ports %q and %q both use %s port %d", other, name, p.Protocol, p.Number)
		}
		names[p] = name
	}
	return nil
}

// Returns the ingress of a service whose own ingress is i, combined with that
// of every interface it implements.
//
// implemented holds the ingress of each interface the service implements, by
// interface reference. A port name declared twice is an error, even with the
// same number, since each declaration gives the port a purpose and two
// purposes cannot be told apart. So is a port that two names use. Fails with
// [ErrInvalidIngress].
func (i Ingress) Combine(implemented map[string]Ingress) (Ingress, error) {
	combined := maps.Clone(i)
	if combined == nil {
		combined = make(Ingress)
	}
	origin := make(map[string]string)
	for _, ref := range slices.Sorted(maps.Keys(implemented)) {
		for _, name := range slices.Sorted(maps.Keys(implemented[ref])) {
			if err := i.checkUndeclared(name, ref, origin); err != nil {
				return nil, err
			}
			combined[name] = implemented[ref][name]
			origin[name] = ref
		}
	}
	if err := combined.Validate(); err != nil {
		return nil, err
	}
	return combined, nil
}

// Fails with [ErrInvalidIngress] when the port name is already declared by the
// service in i or by another interface (origin, by name).
func (i Ingress) checkUndeclared(name, ref string, origin map[string]string) error {
	if _, ok := i[name]; ok {
		return crex.Newf(ErrInvalidIngress, "port %q is declared by the service and by interface %s", name, ref)
	}
	if prev, ok := origin[name]; ok {
		return crex.Newf(ErrInvalidIngress, "port %q is declared by interfaces %s and %s", name, prev, ref)
	}
	return nil
}
