// Package compute creates and runs instances.
//
// A [Provider] creates and runs instances on one type of infrastructure.
// [NewLocalProvider] returns the provider of the local instance, given the
// directories it keeps its files in:
//
//	p, err := compute.NewLocalProvider(limaDir, limaHome, tempDir)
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
// An instance boots with the user data in its [InstanceInfo], which the
// provider passes on without reading it, and the ports in it are reachable
// at [Provider.InstanceAddress]. What runs on the instance comes from its
// image. [Provider.ReadInstanceState] returns the [InstanceState] of an
// instance: [StateNotCreated], [StateStopped], or [StateStarted].
//
// The local provider runs one Lima VM through the [lima] package.
package compute
