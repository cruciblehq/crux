package resource

import (
	"context"
	"io"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest"
	"github.com/cruciblehq/crux/registry"
)

// Pushes a bundled resource to the registry.
//
// The resource name, type, and version are taken from the manifest. archive is
// the bundle produced by [Pack]. A blueprint with a local resource is refused,
// since it would work only on this machine.
func Push(ctx context.Context, src registry.Source, m manifest.Manifest, archive io.ReadSeeker) error {
	if err := m.Validate(); err != nil {
		return err
	}
	if err := checkPortable(m); err != nil {
		return err
	}
	return src.Push(ctx, m.Resource.Name, string(m.Resource.Type), m.Resource.Version, archive)
}

// Returns a user error when m is a blueprint that cannot be used on other
// machines ([manifest.Blueprint.ValidatePortable]).
func checkPortable(m manifest.Manifest) error {
	bp, ok := m.Config.(*manifest.Blueprint)
	if !ok {
		return nil
	}
	if err := bp.ValidatePortable(); err != nil {
		return crex.From(err).
			Description("failed to push blueprint").
			Reason("the blueprint has a local resource, which exists only on this machine").
			Recovery("Push the service and name it by its registry reference, then try again.").
			Blame(crex.BlameUser).
			Err()
	}
	return nil
}
