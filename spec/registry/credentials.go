package registry

import (
	"context"

	"github.com/cruciblehq/crux/spec/reference"
)

// Supplies the credential to send to a registry.
//
// The client asks for a credential each time it builds a request, so the
// implementation decides which credential each registry gets and when to
// read it.
type Credentials interface {

	// Returns the credential for registry, or an empty string when there is
	// none. An error means a credential may exist but could not be read.
	Credential(ctx context.Context, registry reference.Registry) (string, error)
}
