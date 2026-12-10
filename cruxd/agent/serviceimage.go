package agent

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	containerd "github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/pkg/namespaces"

	"github.com/cruciblehq/crux/spec/agent"
	"github.com/cruciblehq/crux/spec/manifest"
	"github.com/cruciblehq/crux/spec/reference"
	"github.com/cruciblehq/crux/spec/registry"
	"github.com/cruciblehq/crux/spec/registry/cache"
	"github.com/cruciblehq/crux/utils/crex"
)

// Puts the image of service s in the store of b, and keeps it in b.images.
//
// Does nothing more when the store has the image b.images gives for s.
// Otherwise the frozen reference of the service is pulled through the agent's
// archive cache. A service in a registry is pulled with token, which only the
// registry that issued it receives. A local resource is found in the cache,
// where [Client.ImportPackage] put it, and is refused with an error wrapping
// [agent.ErrUnsupportedLocalResource] when the agent does not accept local
// resources. The image must have an entrypoint or a command.
func (c *Client) serviceImage(ctx context.Context, b *blueprint, s manifest.Ref, token pullToken) error {
	ref, err := reference.Parse(s.Ref, string(manifest.TypeService))
	if err != nil {
		return crex.Wrapf(ErrBlueprint, err, "service %q", s.ID)
	}
	if ref.IsLocal() && !c.localResources {
		return crex.Newf(agent.ErrUnsupportedLocalResource, "service %q is the local resource %q, which the agent does not accept", s.ID, ref.LocalPath())
	}
	ctx = namespaces.WithNamespace(ctx, b.namespace)
	img, err := c.keptImage(ctx, b, s.ID)
	if err != nil {
		return err
	}
	if img == nil {
		if img, err = c.pullImage(ctx, ref, token); err != nil {
			return err
		}
	}
	if err := c.checkCommand(ctx, img, s.ID); err != nil {
		return err
	}
	b.images[s.ID] = agent.ImageID(img.Name())
	return nil
}

// Returns the image b.images gives for service id, from the namespace of ctx.
//
// Returns nil when b.images gives no image for the service, or the store no
// longer has it.
func (c *Client) keptImage(ctx context.Context, b *blueprint, id string) (containerd.Image, error) {
	imgID, ok := b.images[id]
	if !ok {
		return nil, nil
	}
	img, err := c.image(ctx, imgID)
	if errors.Is(err, agent.ErrImageNotFound) {
		return nil, nil
	}
	return img, err
}

// Checks that img, the image of service id, has an entrypoint or a command.
func (c *Client) checkCommand(ctx context.Context, img containerd.Image, id string) error {
	_, cfg, err := readImageConfig(ctx, c.conn.ContentStore(), img.Target())
	if err != nil {
		return err
	}
	if len(cfg.Config.Entrypoint) == 0 && len(cfg.Config.Cmd) == 0 {
		return crex.Newf(ErrBlueprint, "image of service %q has no entrypoint or command", id)
	}
	return nil
}

// Pulls the frozen reference ref and imports its image into the namespace of
// ctx.
//
// The archive goes through the agent's archive cache, which keeps only its
// extracted copy once the image is imported. For a registry, token is sent
// only if the registry issued it. An archive whose digest is not the digest
// of the reference is refused with an error wrapping [agent.ErrInvalidDigest].
// Returns the imported image, named by the digest of its manifest.
func (c *Client) pullImage(ctx context.Context, ref *reference.Reference, token pullToken) (containerd.Image, error) {
	var client *registry.Client
	if !ref.IsLocal() {
		var err error
		if client, err = registry.NewClient(ref.Registry(), token, nil); err != nil {
			return nil, crex.Wrap(ErrPull, err)
		}
	}
	result, err := registry.Pull(ctx, client, c.cache, ref)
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
		return nil, crex.Newf(agent.ErrInvalidDigest, "archive of %q has digest %q where %q is expected", ref, pulled, ref.Digest())
	}
	img, err := c.importImageFile(ctx, filepath.Join(result.Extracted, manifest.ImageFile))
	if err != nil {
		return nil, err
	}
	if err := c.cache.DeleteArchive(result.Digest); err != nil {
		logFailure("cannot remove a package archive from the cache", "cruxd removes the archive with its package when it trims the cache.", err, "digest", result.Digest)
	}
	return img, nil
}

// Imports the OCI image archive at path into the namespace of ctx and returns
// its first image, named by the digest of its manifest.
func (c *Client) importImageFile(ctx context.Context, path string) (containerd.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, crex.Wrap(ErrImport, err)
	}
	defer f.Close()
	return c.importArchive(ctx, f)
}
