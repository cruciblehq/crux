package recipe

import (
	"context"
	"errors"
	"io"
	"log/slog"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest"
	"github.com/cruciblehq/crux/registry"
)

// Text written as created_by in the final exported image's history.
const createdByExport = "crux: export"

// Orchestrates a recipe build pipeline against an instance.
//
// Drives the stage pipeline: imports base images and executes each step in
// order. The final image is exported as an OCI tar archive.
type Builder struct {
	src     registry.Source // Registry access for pulling base images.
	workdir string          // Manifest directory.
	agent   agent.Agent     // Agent on the instance that runs the build.
}

// Returns a new Builder.
//
// src provides registry access for pulling base images. workdir is the
// directory containing the manifest and is the root for resolving copy step
// sources. a is the open agent on the instance that runs the build.
func NewBuilder(src registry.Source, workdir string, a agent.Agent) *Builder {
	return &Builder{
		src:     src,
		workdir: workdir,
		agent:   a,
	}
}

// Executes a recipe and writes the output image to w as an OCI tar archive.
//
// Each stage resolves its base image and executes its steps in order. The
// image produced by the last stage is the output. When set, entrypoint
// becomes the image entrypoint. The recipe must be valid, so it has at least
// one stage. Every image and container of the build belongs to one lease,
// which is deleted when the build ends.
func (b *Builder) Build(ctx context.Context, recipe manifest.Recipe, entrypoint []string, w io.Writer) error {
	if err := recipe.Validate(); err != nil {
		return err
	}

	lease, err := b.agent.CreateLease(ctx)
	if err != nil {
		return crex.Wrap(ErrBuild, err)
	}
	defer b.deleteLease(ctx, lease)

	ctr, err := b.runAllStages(ctx, lease, recipe)
	if err != nil {
		return err
	}
	if err := b.setEntrypoint(ctx, ctr, entrypoint); err != nil {
		return err
	}
	return b.exportImage(ctx, ctr, w)
}

// Deletes the build's lease, even when ctx has ended.
//
// The agent also deletes the lease when the request that holds it ends, so a
// failure here is handled, and only logged at debug level.
func (b *Builder) deleteLease(ctx context.Context, lease agent.LeaseID) {
	if err := b.agent.DeleteLease(context.WithoutCancel(ctx), lease); err != nil {
		slog.DebugContext(ctx, "failed to delete the build's lease",
			"lease", lease,
			"error", err,
		)
	}
}

// Runs recipe's stages in order in the lease, and returns the container of the
// last stage.
//
// Each earlier stage's container is deleted when the next stage starts.
func (b *Builder) runAllStages(ctx context.Context, lease agent.LeaseID, recipe manifest.Recipe) (agent.ContainerID, error) {
	stageImages := make(map[string]agent.ImageID)
	var current agent.ContainerID
	for i := range recipe {
		if current != "" {
			b.agent.DeleteContainer(ctx, current)
		}
		id, err := b.runStage(ctx, lease, i+1, &recipe[i], stageImages)
		if err != nil {
			return "", err
		}
		current = id
	}
	return current, nil
}

// Sets the image entrypoint on the container before it is committed.
//
// The entrypoint comes from the resource configuration rather than from a
// step, so it is applied as an image configuration update after all stages
// and steps have run.
func (b *Builder) setEntrypoint(ctx context.Context, ctr agent.ContainerID, entrypoint []string) error {
	if len(entrypoint) == 0 {
		return nil
	}
	cfg, err := b.agent.ReadContainerImageConfig(ctx, ctr)
	if err != nil {
		return crex.Wrap(ErrBuild, err)
	}
	cfg.Entrypoint = entrypoint
	if err := b.agent.UpdateContainerImageConfig(ctx, ctr, cfg); err != nil {
		return crex.Wrap(ErrBuild, err)
	}
	return nil
}

// Commits the container and writes its image to w as an OCI tar archive.
func (b *Builder) exportImage(ctx context.Context, ctr agent.ContainerID, w io.Writer) error {
	ref, err := b.agent.CommitContainer(ctx, ctr, createdByExport)
	if err != nil {
		return commitError(err)
	}
	if err := b.agent.ExportImage(ctx, ref, w); err != nil {
		return crex.Wrap(ErrBuild, err)
	}
	return nil
}

// Wraps err, a failure to commit one of the build's containers.
//
// A file an image cannot store was left by the recipe's steps, so the user
// learns to change them.
func commitError(err error) error {
	b := crex.From(crex.Wrap(ErrBuild, err))
	if errors.Is(err, agent.ErrUnsupportedFile) {
		b.Recovery("Change the steps in crucible.yaml so they leave no such file, such as by removing access control lists with setfacl -b, then build again.")
	}
	return b.Err()
}
