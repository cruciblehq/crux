package main

import (
	"context"

	"github.com/cruciblehq/crux/reference"
)

// The configured registries' credentials.
//
// A credential is read from the secrets directory only when a request to its
// registry is made.
type registryCredentials struct {
	names map[reference.Registry]string // Name of the configured registry whose credential each registry gets.
}

// Returns the stored credential for r, or an empty string when r is not
// configured or has no credential.
func (rc registryCredentials) Credential(_ context.Context, r reference.Registry) (string, error) {
	name, ok := rc.names[r]
	if !ok {
		return "", nil
	}
	return readRegistryCredential(name)
}
