package containerd

import (
	"context"
	"io"
	"log/slog"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/crex"
)

// Puts the bundle r into the agent's bundle cache.
//
// The bundle is a local resource crux packed. [Agent.CreateBlueprint] finds
// it by its digest when a service names that local resource frozen to the
// digest, so the agent never reads the local file itself. Refused with
// [agent.ErrUnsupportedLocalResource] when the agent does not accept local
// resources. Returns the bundle's digest in the cache. The bundle cache is
// trimmed afterwards ([Agent.trimCache]).
func (a *Agent) ImportBundle(ctx context.Context, r io.Reader) (_ string, err error) {
	defer describe(&err, "failed to import a bundle")
	if err := a.checkOpen(); err != nil {
		return "", err
	}
	if !a.localResources {
		return "", crex.Newf(agent.ErrUnsupportedLocalResource, "the agent does not accept bundles of local resources")
	}
	entry, err := a.cache.Put("", r)
	if err != nil {
		return "", crex.Wrap(ErrImport, err)
	}
	slog.DebugContext(ctx, "bundle cached", "digest", entry.Digest)
	a.trimCache(ctx)
	return entry.Digest, nil
}
