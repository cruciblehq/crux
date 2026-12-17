package recipe

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest"
)

// Persistent mutable build state within a single stage.
//
// Tracks the cumulative effect of standalone modifier steps (shell, workdir,
// user, env) that persist across subsequent steps in the same stage.
type stageState struct {
	name    string            // The stage's name, or its number when it has no name.
	shell   string            // Current shell executable, empty means /bin/sh.
	workdir string            // Current working directory override, empty uses image default.
	user    string            // Current user override in uid:gid format, empty uses image default.
	env     map[string]string // Accumulated environment overrides for subsequent steps.
}

// Returns a build container's options: the instance's network, a writable root
// filesystem, /dev, and the capabilities installing software takes as root,
// such as changing the owners of files, the users of processes, and the
// capabilities of files.
func buildOptions() agent.ExecOptions {
	return agent.ExecOptions{
		HostNetwork:  true,
		WritableRoot: true,
		SystemMounts: []agent.SystemMount{
			agent.SystemMountDev,
			agent.SystemMountDevpts,
			agent.SystemMountShm,
		},
		Capabilities: []agent.Capability{
			agent.CapabilityAuditWrite,
			agent.CapabilityChown,
			agent.CapabilityDACOverride,
			agent.CapabilityFowner,
			agent.CapabilityFsetid,
			agent.CapabilityKill,
			agent.CapabilitySetfcap,
			agent.CapabilitySetgid,
			agent.CapabilitySetpcap,
			agent.CapabilitySetuid,
			agent.CapabilitySysChroot,
		},
	}
}

// Runs a single stage in the lease.
//
// Imports the base image and executes each step in order. stageImages is
// updated with the final committed image ref under the stage name when the
// stage has a name, making it available as a copy source for later stages.
// The caller is responsible for removing the returned container.
func (b *Builder) runStage(ctx context.Context, lease agent.LeaseID, num int, stage *manifest.Stage, stageImages map[string]agent.ImageID) (agent.ContainerID, error) {
	// Build steps need network access, such as to fetch packages, and to act
	// as root on the image's files, so the build asks for both.
	ctr, err := b.importBase(ctx, lease, stage, buildOptions())
	if err != nil {
		return "", crex.At(crex.Wrap(ErrBuild, err), "stage", num)
	}

	state := &stageState{name: cmp.Or(stage.Name, strconv.Itoa(num))}
	for j := range stage.Steps {
		step := &stage.Steps[j]
		if err := b.executeStep(ctx, ctr, step, state, stageImages); err != nil {
			b.agent.RemoveContainer(ctx, ctr)
			return "", stepError(err, state.name, step)
		}
	}

	if stage.Name != "" {
		img, err := b.agent.CommitContainer(ctx, ctr, fmt.Sprintf("crux: stage %s", stage.Name))
		if err != nil {
			b.agent.RemoveContainer(ctx, ctr)
			return "", crex.At(crex.Wrap(ErrBuild, err), "stage", num)
		}
		stageImages[stage.Name] = img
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
// a container from it in the lease.
//
// When stage.From is empty the stage starts from scratch and a minimal empty
// OCI image is imported. When From is set, the referenced runtime is pulled
// and its image archive ([manifest.ImageFile]) is imported through the agent.
func (b *Builder) importBase(ctx context.Context, lease agent.LeaseID, stage *manifest.Stage, opts agent.ExecOptions) (agent.ContainerID, error) {
	if stage.From == "" {
		return b.importScratch(ctx, lease, opts)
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
		return "", crex.Wrap(ErrBuild, crex.Explain(err))
	}
	defer f.Close()

	img, err := b.agent.ImportImage(ctx, lease, f)
	if err != nil {
		return "", err
	}
	return b.agent.CreateContainer(ctx, lease, img, opts)
}

// Creates and imports a minimal empty (scratch) OCI image into the lease.
//
// The image has no layers and an empty configuration. It is imported through
// the agent and a container is created from it in the lease.
func (b *Builder) importScratch(ctx context.Context, lease agent.LeaseID, opts agent.ExecOptions) (agent.ContainerID, error) {
	pr, pw := io.Pipe()
	go func() {
		pw.CloseWithError(writeScratchTar(pw, runtime.GOARCH))
	}()
	img, err := b.agent.ImportImage(ctx, lease, pr)
	if err != nil {
		return "", err
	}
	return b.agent.CreateContainer(ctx, lease, img, opts)
}
