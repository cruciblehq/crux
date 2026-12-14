package recipe

import (
	"context"
	"io"
	"log/slog"

	"github.com/cruciblehq/crux/spec/agent"
	"github.com/cruciblehq/crux/spec/manifest"
	"github.com/cruciblehq/crux/spec/registry"
	"github.com/cruciblehq/crux/utils/crex"
)

// Text written as created_by in the history of the final exported image.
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
// which is removed when the build ends.
func (b *Builder) Build(ctx context.Context, recipe *manifest.Recipe, entrypoint []string, w io.Writer) error {
	if err := recipe.Validate(); err != nil {
		return err
	}

	lease, err := b.agent.CreateLease(ctx)
	if err != nil {
		return crex.Wrap(ErrBuild, err)
	}
	defer func() {
		// cruxd removes what the lease holds once it goes unused, so a failure here is handled.
		if err := b.agent.RemoveLease(context.WithoutCancel(ctx), lease); err != nil {
			slog.Debug("lease of the build was not removed", "error", err)
		}
	}()

	ctr, err := b.runStages(ctx, lease, recipe)
	if err != nil {
		return err
	}
	if err := b.setEntrypoint(ctx, ctr, entrypoint); err != nil {
		return err
	}
	return b.exportImage(ctx, ctr, w)
}

// Runs the stages of recipe in order in the lease, and returns the container
// of the last stage.
//
// The container of each earlier stage is removed when the next stage starts.
func (b *Builder) runStages(ctx context.Context, lease agent.LeaseID, recipe *manifest.Recipe) (agent.ContainerID, error) {
	stageImages := make(map[string]agent.ImageID)
	var current agent.ContainerID
	for i := range recipe.Stages {
		if current != "" {
			b.agent.RemoveContainer(ctx, current)
		}
		id, err := b.runStage(ctx, lease, i+1, &recipe.Stages[i], stageImages)
		if err != nil {
			return "", err
		}
		current = id
	}
	return current, nil
}

// Sets the image entrypoint on the container before it is committed.
//
// The entrypoint comes from the resource config rather than from a step, so
// it is applied as an image config update after all stages and steps have
// run.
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
		return crex.Wrap(ErrBuild, err)
	}
	if err := b.agent.ExportImage(ctx, ref, w); err != nil {
		return crex.Wrap(ErrBuild, err)
	}
	return nil
}
