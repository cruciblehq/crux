package service

import (
	"context"
	"io"

	"github.com/cruciblehq/crux/crux/compute"
	"github.com/cruciblehq/crux/crux/resource/recipe"
	"github.com/cruciblehq/crux/spec/manifest"
	"github.com/cruciblehq/crux/spec/registry"
)

// Builds a Crucible service resource from its configuration.
//
// Drives the shared recipe pipeline against the local instance, wiring the
// configured entrypoint into the produced image.
type Builder struct {
	src     registry.Source // Registry access for pulling base images.
	workdir string          // Manifest directory, used as the root for resolving copy step sources.
}

// Returns a new Builder.
//
// src provides registry access for pulling base images. workdir is the
// directory containing the manifest and is the root for resolving copy step
// sources.
func NewBuilder(src registry.Source, workdir string) *Builder {
	return &Builder{
		src:     src,
		workdir: workdir,
	}
}

// Builds the service described by cfg and writes its image to w.
//
// Connects to the agent on the local instance and runs the recipe with the
// service entrypoint. The image is an OCI tar archive.
func (b *Builder) Build(ctx context.Context, cfg *manifest.Service, w io.Writer) error {
	provider, err := compute.ProviderFor(compute.Local)
	if err != nil {
		return err
	}
	client, err := provider.ConnectInstance(ctx, compute.DefaultLocalInstanceID())
	if err != nil {
		return err
	}
	defer client.Close()

	return recipe.NewBuilder(b.src, b.workdir, client).Build(ctx, &cfg.Recipe, cfg.Entrypoint, w)
}
