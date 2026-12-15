package main

import (
	"github.com/cruciblehq/crux/compute"
	"github.com/cruciblehq/crux/crex"
)

// Returns the compute provider named name, keeping its files in the
// directories of crux.
//
// Fails with [compute.ErrUnsupportedProvider] when crux has no provider of
// that name.
func providerFor(name compute.ProviderName) (compute.Provider, error) {
	switch name {
	case compute.Local:
		return compute.NewLocalProvider(limaDir(), limaHomeDir(), tempDir())
	default:
		return nil, crex.Newf(compute.ErrUnsupportedProvider, "no compute provider is named %q", name)
	}
}
