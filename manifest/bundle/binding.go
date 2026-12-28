package bundle

import "github.com/cruciblehq/crux/crex"

// The service a dependency is bound to, and the ports of that service the
// dependent may reach.
type Binding struct {
	Service string   `codec:"service"`         // ID of the service the dependency is bound to.
	Ports   []string `codec:"ports,omitempty"` // Names of the ports the dependent may reach.
}

// Checks that every port the binding names exists on target, the service it
// is bound to.
//
// Fails with [ErrInvalidBinding].
func (b Binding) ValidatePorts(target Service) error {
	for _, name := range b.Ports {
		if _, ok := target.Ingress[name]; !ok {
			return crex.Newf(ErrInvalidBinding, "service %q has no port %q", b.Service, name)
		}
	}
	return nil
}
