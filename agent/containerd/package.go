package containerd

import (
	"context"
	"io"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/crex"
)

// Puts the package archive r into the agent's archive cache.
//
// The archive is a local resource crux packed. [Agent.CreateBlueprint] finds
// it by its digest when a service names that local resource frozen to the
// digest, so the agent never reads the local file itself. Refused with an
// error wrapping [agent.ErrUnsupportedLocalResource] when the agent does not
// accept local resources. Returns the digest of the archive in the cache. The
// package cache is trimmed afterwards ([Agent.trimCache]).
func (a *Agent) ImportPackage(_ context.Context, r io.Reader) (string, error) {
	if err := a.checkOpen(); err != nil {
		return "", err
	}
	if !a.localResources {
		return "", crex.Newf(agent.ErrUnsupportedLocalResource, "the agent does not accept package archives of local resources")
	}
	entry, err := a.cache.Put("", r)
	if err != nil {
		return "", crex.Wrap(ErrImport, err)
	}
	a.trimCache()
	return entry.Digest, nil
}
