package recipe

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strconv"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest"
	"github.com/cruciblehq/crux/manifest/bundle"
)

// Persistent mutable build state within a single stage.
//
// Tracks the cumulative effect of standalone modifier steps (shell, workdir,
// user, environment variables) that persist across subsequent steps in the
// same stage.
type stageState struct {
	name    string            // The stage's name, or its number when it has no name.
	shell   string            // Current shell executable, empty means /bin/sh.
	workdir string            // Current working directory override, empty uses image default.
	user    string            // Current user override in uid:gid format, empty uses image default.
	env     map[string]string // Accumulated environment overrides for subsequent steps.
}

// Runs a single stage in the lease.
//
// Imports the base image and executes each step in order. stageImages is
// updated with the final committed image ref under the stage name when the
// stage has a name, making it available as a copy source for later stages.
// The caller is responsible for deleting the returned container.
func (b *Builder) runStage(ctx context.Context, lease agent.LeaseID, num int, stage *manifest.Stage, stageImages map[string]agent.ImageID) (agent.ContainerID, error) {
	// The agent's build profile gives the steps what building takes, such as
	// network access to fetch packages and acting as root on the image's files.
	ctr, err := b.importBase(ctx, lease, stage)
	if err != nil {
		return "", crex.At(crex.Wrap(ErrBuild, err), "stage", num)
	}

	state := &stageState{name: cmp.Or(stage.Name, strconv.Itoa(num))}
	slog.DebugContext(ctx, "stage started",
		"stage", state.name,
		"from", stage.From,
		"container", ctr,
	)
	for j := range stage.Steps {
		step := &stage.Steps[j]
		if err := b.executeStep(ctx, ctr, step, state, stageImages); err != nil {
			b.agent.DeleteContainer(ctx, ctr)
			return "", stepError(err, state.name, step)
		}
	}

	if stage.Name != "" {
		img, err := b.agent.CommitContainer(ctx, ctr, fmt.Sprintf("crux: stage %s", stage.Name))
		if err != nil {
			b.agent.DeleteContainer(ctx, ctr)
			return "", crex.At(commitError(err), "stage", num)
		}
		stageImages[stage.Name] = img
		slog.DebugContext(ctx, "stage committed",
			"stage", stage.Name,
			"image", img,
		)
	}

	return ctr, nil
}

// Adds to err, the failure of step in the stage named stage, where the step is.
// A command that failed is the user's fault, and the user can fix the step.
func stepError(err error, stage string, step *manifest.Step) error {
	err = crex.AtName(crex.At(crex.Wrap(ErrBuild, err), "line", step.Position.Line), "stage", stage)
	if !errors.Is(err, ErrStepFailed) {
		return err
	}
	return crex.From(err).
		Description("build step %s failed", stepLabel(stage, step)).
		Recovery("Check the output above, fix the step in crucible.yaml, then build again.").
		Blame(crex.BlameUser).
		Err()
}

// Resolves and imports the base image for a stage into the lease, and creates
// a container from it in the lease, with the agent's build profile.
//
// When stage.From is empty the stage starts from scratch and a minimal empty
// OCI image is imported. When From is set, the referenced runtime is pulled
// and its image archive ([manifest.ImageFile]) is imported through the agent.
func (b *Builder) importBase(ctx context.Context, lease agent.LeaseID, stage *manifest.Stage) (agent.ContainerID, error) {
	if stage.From == "" {
		return b.importScratch(ctx, lease)
	}

	ref, err := b.src.Parse(string(manifest.TypeRuntime), stage.From)
	if err != nil {
		return "", err
	}

	result, err := b.src.Pull(ctx, ref)
	if err != nil {
		return "", err
	}

	f, err := os.Open(filepath.Join(result.Extracted, manifest.ImageFile))
	if err != nil {
		return "", crex.Wrapf(ErrBuild, crex.Explain(err), "file %s could not be opened", filepath.Join(result.Extracted, manifest.ImageFile))
	}
	defer f.Close()

	img, err := b.agent.ImportImage(ctx, lease, f)
	if err != nil {
		return "", err
	}
	return b.agent.CreateContainer(ctx, lease, img, bundle.ProfileBuild, agent.ExecOptions{})
}

// Creates and imports a minimal empty (scratch) OCI image into the lease.
//
// The image has no layers and an empty configuration. It is imported through
// the agent and a container is created from it in the lease, with the agent's
// build profile.
func (b *Builder) importScratch(ctx context.Context, lease agent.LeaseID) (agent.ContainerID, error) {
	pr, pw := io.Pipe()
	go func() {
		pw.CloseWithError(writeScratchTar(pw, runtime.GOARCH))
	}()
	img, err := b.agent.ImportImage(ctx, lease, pr)
	if err != nil {
		return "", err
	}
	return b.agent.CreateContainer(ctx, lease, img, bundle.ProfileBuild, agent.ExecOptions{})
}
