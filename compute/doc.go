// Package compute creates instances and talks to cruxd on them.
//
// A [Provider] creates and runs instances on one type of infrastructure.
// Callers look one up by name with [ProviderFor]:
//
//	p, err := compute.ProviderFor(compute.Local)
//
// Provider methods block until the instance reaches the expected state. If it
// does not, the provider reverts partial changes and returns an error.
// Cancelling the context aborts a long call.
//
// CreateInstance returns the identifier that every later call uses:
//
//	id, err := p.CreateInstance(ctx, imageID, info)
//	err = p.StopInstance(ctx, id)
//	err = p.StartInstance(ctx, id)
//	err = p.RemoveInstance(ctx, id)
//
// [Provider.ReadInstanceState] returns the [InstanceState] of an instance:
// [StateNotCreated], [StateStopped], or [StateStarted].
// [Provider.ConnectInstance] opens a session with cruxd on a started instance.
//
// The local provider runs one Lima VM through the [lima] package.
package compute
