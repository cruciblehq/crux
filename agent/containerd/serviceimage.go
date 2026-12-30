package containerd

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"

	containerd "github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/pkg/namespaces"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest"
	"github.com/cruciblehq/crux/manifest/bundle"
	"github.com/cruciblehq/crux/reference"
	"github.com/cruciblehq/crux/registry"
	"github.com/cruciblehq/crux/registry/cache"
)

// Puts every service's image in the blueprint's store, pulled with token.
func (a *Agent) storeAllServiceImages(ctx context.Context, b *blueprint, token pullToken) error {
	for _, s := range b.info.Services {
		if err := a.serviceImage(ctx, b, s, token); err != nil {
			return err
		}
	}
	return nil
}

// Puts every service's image back in the blueprint's store, logging the images
// that cannot be put back at debug level, since a service's image is pulled
// again when the service needs it.
func (a *Agent) restoreAllImages(ctx context.Context, b *blueprint) {
	for _, s := range b.info.Services {
		if err := a.serviceImage(ctx, b, s, pullToken{}); err != nil {
			logHandledFailure(ctx, "failed to restore a service's image", err, "service", s.ID)
		}
	}
}

// Puts service s's image in b's namespace, and keeps its ID in b.images.
//
// A local reference is refused with [agent.ErrUnsupportedLocalResource] when
// the agent does not accept local resources. The image b.images gives for s
// is used when the namespace still has it. Otherwise the reference is pulled
// ([Agent.pullImage]); a local one is found in the bundle cache, where
// [Agent.ImportBundle] put it. Fails with [ErrBlueprint] when the reference
// does not parse, or the image has no entrypoint or command.
func (a *Agent) serviceImage(ctx context.Context, b *blueprint, s bundle.Service, token pullToken) error {
	ref, err := reference.Parse(s.Ref, string(manifest.TypeService))
	if err != nil {
		return crex.Wrapf(ErrBlueprint, err, "service %q", s.ID)
	}
	if ref.IsLocal() && !a.localResources {
		return crex.Newf(agent.ErrUnsupportedLocalResource, "service %q is the local resource %q, which the agent does not accept", s.ID, ref.LocalPath())
	}
	ctx = namespaces.WithNamespace(ctx, b.namespace)
	img, err := a.keptImage(ctx, b, s.ID)
	if err != nil {
		return err
	}
	if img == nil {
		if img, err = a.pullImage(ctx, ref, token); err != nil {
			return err
		}
		slog.DebugContext(ctx, "service image pulled",
			"service", s.ID,
			"image", img.Name(),
		)
	}
	if err := a.checkCommand(ctx, img, s.ID); err != nil {
		return err
	}
	b.images[s.ID] = agent.ImageID(img.Name())
	return nil
}

// Returns the image b.images gives for service id, from ctx's namespace.
//
// Returns nil when b.images gives no image for the service, or the store no
// longer has it.
func (a *Agent) keptImage(ctx context.Context, b *blueprint, id string) (containerd.Image, error) {
	imgID, ok := b.images[id]
	if !ok {
		return nil, nil
	}
	img, err := a.image(ctx, imgID)
	if errors.Is(err, agent.ErrImageNotFound) {
		return nil, nil
	}
	return img, err
}

// Checks that img, the image of service id, has an entrypoint or a command.
func (a *Agent) checkCommand(ctx context.Context, img containerd.Image, id string) error {
	_, cfg, err := readImageConfig(ctx, a.conn.ContentStore(), img.Target())
	if err != nil {
		return err
	}
	if len(cfg.Config.Entrypoint) == 0 && len(cfg.Config.Cmd) == 0 {
		return crex.Newf(ErrBlueprint, "image of service %q has no entrypoint or command", id)
	}
	return nil
}

// Pulls the frozen reference ref and imports its image into ctx's namespace.
//
// The bundle goes through the agent's bundle cache, which keeps only its
// extracted copy once the image is imported. For a registry, token is sent
// only if the registry issued it. A bundle whose digest is not the reference's
// digest is refused with [agent.ErrInvalidDigest]. Returns the imported image,
// named by its manifest's digest.
func (a *Agent) pullImage(ctx context.Context, ref *reference.Reference, token pullToken) (containerd.Image, error) {
	var client *registry.Client
	if !ref.IsLocal() {
		c, err := registry.NewClient(ref.Registry(), token, nil)
		if err != nil {
			return nil, crex.Wrap(ErrPull, err)
		}
		client = c
	}
	result, err := registry.Pull(ctx, client, a.cache, ref)
	if errors.Is(err, cache.ErrInvalidArchive) {
		return nil, crex.Wrap(agent.ErrInvalidDigest, err)
	}
	if err != nil {
		return nil, crex.Wrap(ErrPull, err)
	}
	pulled, err := reference.ParseDigest(result.Digest)
	if err != nil {
		return nil, crex.Wrap(ErrPull, err)
	}
	if !pulled.Equal(ref.Digest()) {
		return nil, crex.Newf(agent.ErrInvalidDigest, "the archive of %q has digest %q where %q is expected", ref, pulled, ref.Digest())
	}
	img, err := a.importImageFile(ctx, filepath.Join(result.Extracted, manifest.ImageFile))
	if err != nil {
		return nil, err
	}
	if err := a.cache.DeleteArchive(result.Digest); err != nil {
		// The cache deletes the archive with its entry when it trims.
		logHandledFailure(ctx, "failed to delete a bundle's archive from the cache", err, "digest", result.Digest)
	}
	return img, nil
}

// Imports the OCI image archive at path into ctx's namespace and returns its
// first image, named by its manifest's digest.
func (a *Agent) importImageFile(ctx context.Context, path string) (containerd.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, crex.Wrapf(ErrImport, crex.Explain(err), "file %s could not be opened", path)
	}
	defer f.Close()
	return a.importArchive(ctx, f)
}
