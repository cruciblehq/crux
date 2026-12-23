package manifest

// The service of a blueprint that a dependency is bound to.
type Binding struct {
	Service string `codec:"service"` // ID of the service the dependency is bound to.
}
