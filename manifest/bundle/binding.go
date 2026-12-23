package bundle

// The service a dependency is bound to, and the ports of that service the
// dependent may reach.
type Binding struct {
	Service string   `codec:"service"`         // ID of the service the dependency is bound to.
	Ports   []string `codec:"ports,omitempty"` // Names of the ports the dependent may reach.
}
