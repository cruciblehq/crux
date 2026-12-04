package recipe

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/cruciblehq/crux/compute"
	"github.com/cruciblehq/spec/agent"
	"github.com/cruciblehq/spec/manifest"
	"github.com/cruciblehq/utils-go/archive"
	"github.com/cruciblehq/utils-go/crex"
)

// Shell used to execute a Run step when neither the step nor the stage
// specifies one.
const defaultShell = "/bin/sh"

// slog attribute value marking a build log line as standard output.
const logStreamStdout = "stdout"

// slog attribute value marking a build log line as standard error.
const logStreamStderr = "stderr"

// Executes a single step, dispatching to the appropriate handler.
//
// Run steps invoke the command in the live container. Copy steps apply a tar
// archive of local files, or of files exported from a prior stage, to the
// container. Unpack steps extract a local archive into the container.
// Standalone modifier steps update the persistent stage state and optionally
// update the image configuration. Platform groups recurse over their children
// when the target platform matches.
func (b *Builder) executeStep(ctx context.Context, ctr agent.ContainerID, step *manifest.Step, state *stageState, stageImages map[string]agent.ImageID) error {
	if step.Platform != "" && len(step.Steps) > 0 {
		return b.executePlatformGroup(ctx, ctr, step, state, stageImages)
	}

	if step.Platform != "" && !matchesBuildPlatform(step.Platform) {
		return nil
	}

	switch {
	case step.Run != "":
		return b.runStep(ctx, ctr, step, state)
	case step.Copy != "":
		return b.copyStep(ctx, ctr, step, state, stageImages)
	case step.Unpack != "":
		return b.unpackStep(ctx, ctr, step, state)
	default:
		return b.applyModifierStep(ctx, ctr, step, state)
	}
}

// Executes a platform-scoped group of steps when the platform matches.
//
// Group-level modifier fields are applied to the persistent stage state before
// the children are executed. If the platform does not match the current build
// target, all children are skipped.
func (b *Builder) executePlatformGroup(ctx context.Context, ctr agent.ContainerID, step *manifest.Step, state *stageState, stageImages map[string]agent.ImageID) error {
	if !matchesBuildPlatform(step.Platform) {
		return nil
	}
	if hasModifiers(step) {
		applyStateModifiers(state, step)
	}
	for i := range step.Steps {
		if err := b.executeStep(ctx, ctr, &step.Steps[i], state, stageImages); err != nil {
			return err
		}
	}
	return nil
}

// Executes a Run step inside the live container.
//
// Starts the container, execs the command with the effective shell, environment,
// workdir, and user from the persistent stage state merged with any step-local
// overrides, then stops the container. Filesystem changes accumulate in the
// container's writable snapshot.
func (b *Builder) runStep(ctx context.Context, ctr agent.ContainerID, step *manifest.Step, state *stageState) error {
	shell := state.shell
	if step.Shell != "" {
		shell = step.Shell
	}
	if shell == "" {
		shell = defaultShell
	}

	workdir := state.workdir
	if step.Workdir != "" {
		workdir = step.Workdir
	}

	user := state.user
	if step.User != "" {
		user = step.User
	}

	if err := b.agent.StartContainer(ctx, ctr); err != nil {
		return err
	}
	defer b.agent.StopContainer(context.WithoutCancel(ctx), ctr)

	env := maps.Clone(state.env)
	maps.Copy(env, step.Env)
	code, err := b.agent.ExecContainer(ctx, ctr,
		newStreamWriter(slog.LevelInfo, logStreamStdout),
		newStreamWriter(slog.LevelInfo, logStreamStderr),
		step.Run,
		agent.ExecOptions{
			Shell:   shell,
			Env:     env,
			Workdir: workdir,
			User:    user,
		})
	if err != nil {
		return err
	}
	if code != 0 {
		return crex.Newf(ErrStepFailed, "command exited with code %d", code)
	}
	return nil
}

// Executes a Copy step by applying a tar archive to the container.
//
// For local copies the source path is resolved relative to the manifest
// directory. For cross-stage copies (src of the form "stageName:/path")
// the source is extracted from the named stage's committed image. A destination
// of "." places the copy in the current workdir, or the image root when no
// workdir is set, under the name of the source.
func (b *Builder) copyStep(ctx context.Context, ctr agent.ContainerID, step *manifest.Step, state *stageState, stageImages map[string]agent.ImageID) error {
	src, dest, ok := strings.Cut(step.Copy, " ")
	if !ok {
		return crex.Newf(ErrBuild, "malformed copy step %q, expected \"src dest\"", step.Copy)
	}

	workdir := state.workdir
	if step.Workdir != "" {
		workdir = step.Workdir
	}
	stageName, srcPath, crossStage := strings.Cut(src, ":")
	if !crossStage {
		srcPath = filepath.ToSlash(src)
	}
	if dest == "." || dest == "" {
		dir := workdir
		if dir == "" {
			dir = "/"
		}
		dest = path.Join(dir, path.Base(srcPath))
	}

	if crossStage {
		return b.crossStageCopy(ctx, ctr, stageName, srcPath, dest, stageImages)
	}

	pr, pw := io.Pipe()
	go func() {
		pw.CloseWithError(archive.Write(pw, filepath.Join(b.workdir, src), dest, archive.Tar))
	}()

	return b.agent.ImportContainerFiles(ctx, ctr, pr)
}

// Executes an Unpack step by extracting a local archive into the container.
//
// The local source path is resolved relative to the manifest directory and
// must point to a tar archive, plain or compressed with Gzip or Zstandard. Its
// contents are extracted into the image at the destination, which defaults to
// the current workdir when set, otherwise to the image root. Unlike a copy,
// the archive's entries are unpacked rather than stored as a single file,
// which is how a base filesystem is seeded into a scratch image.
func (b *Builder) unpackStep(ctx context.Context, ctr agent.ContainerID, step *manifest.Step, state *stageState) error {
	src, dest, ok := strings.Cut(step.Unpack, " ")
	if !ok {
		return crex.Newf(ErrBuild, "malformed unpack step %q, expected \"src dest\"", step.Unpack)
	}

	workdir := state.workdir
	if step.Workdir != "" {
		workdir = step.Workdir
	}
	if dest == "." || dest == "" {
		if workdir != "" {
			dest = workdir
		} else {
			dest = "/"
		}
	}

	srcPath := filepath.Join(b.workdir, src)
	f, err := os.Open(srcPath)
	if err != nil {
		return crex.Wrapf(ErrBuild, err, "open archive %q", srcPath)
	}
	defer f.Close()

	pr, pw := io.Pipe()
	go func() {
		pw.CloseWithError(writeUnpackTar(pw, f, dest))
	}()

	return b.agent.ImportContainerFiles(ctx, ctr, pr)
}

// Writes the archive in r to w as an uncompressed tar with its entries moved
// under dest.
//
// The archive may be plain tar, Gzip, or Zstandard. The format is found from
// its leading bytes.
func writeUnpackTar(w io.Writer, r io.Reader, dest string) error {
	format, r, err := archive.DetectFormat(r)
	if err != nil {
		return err
	}
	dr, err := archive.Decompress(r, format)
	if err != nil {
		return crex.Wrapf(ErrBuild, err, "decompress archive")
	}
	defer dr.Close()

	return archive.Rebase(w, dr, "/", dest)
}

// Copies srcPath from the named prior stage into ctr at destPath.
//
// Exports srcPath from the stage's committed image, rewrites the tar paths to
// destPath, and imports the result into ctr.
func (b *Builder) crossStageCopy(ctx context.Context, ctr agent.ContainerID, stageName, srcPath, destPath string, stageImages map[string]agent.ImageID) error {
	stageRef, ok := stageImages[stageName]
	if !ok {
		return crex.Newf(ErrBuild, "unknown stage %q in cross-stage copy", stageName)
	}

	if !path.IsAbs(srcPath) {
		cfg, err := b.agent.ReadImageConfig(ctx, stageRef)
		if err != nil {
			return crex.Wrapf(ErrBuild, err, "read config of stage %q", stageName)
		}
		workdir := cfg.WorkingDir
		if workdir == "" {
			workdir = "/"
		}
		srcPath = path.Join(workdir, srcPath)
	}

	rc, err := b.agent.ExportImageFiles(ctx, stageRef, srcPath)
	if err != nil {
		return crex.Wrapf(ErrBuild, err, "export %q from stage %q", srcPath, stageName)
	}

	pr, pw := io.Pipe()
	go func() {
		err := archive.Rebase(pw, rc, srcPath, destPath)
		rc.Close()
		pw.CloseWithError(err)
	}()

	return b.agent.ImportContainerFiles(ctx, ctr, pr)
}

// Applies a standalone modifier step.
//
// Updates the persistent stage state and, for fields visible in the final
// image (Env, Workdir, User), updates the image configuration as well. Shell
// changes apply only during the build and are not reflected in the image
// config.
func (b *Builder) applyModifierStep(ctx context.Context, ctr agent.ContainerID, step *manifest.Step, state *stageState) error {
	applyStateModifiers(state, step)

	if step.Workdir == "" && step.User == "" && len(step.Env) == 0 {
		return nil
	}

	cfg, err := b.agent.ReadContainerImageConfig(ctx, ctr)
	if err != nil {
		return crex.Wrapf(ErrBuild, err, "read config")
	}
	if step.Workdir != "" {
		cfg.WorkingDir = step.Workdir
	}
	if step.User != "" {
		cfg.User = step.User
	}
	if len(step.Env) > 0 {
		overrides := make([]string, 0, len(step.Env))
		for k, v := range step.Env {
			overrides = append(overrides, fmt.Sprintf("%s=%s", k, v))
		}
		cfg.Env = compute.MergeEnv(cfg.Env, overrides)
	}
	if err := b.agent.UpdateContainerImageConfig(ctx, ctr, cfg); err != nil {
		return crex.Wrapf(ErrBuild, err, "write config")
	}
	return nil
}

// Whether a step has any modifier fields set.
func hasModifiers(s *manifest.Step) bool {
	return s.Shell != "" || s.Workdir != "" || s.User != "" || len(s.Env) > 0
}

// Applies a step's modifier fields to the persistent stage state.
func applyStateModifiers(state *stageState, step *manifest.Step) {
	if step.Shell != "" {
		state.shell = step.Shell
	}
	if step.Workdir != "" {
		state.workdir = step.Workdir
	}
	if step.User != "" {
		state.user = step.User
	}
	for k, v := range step.Env {
		if state.env == nil {
			state.env = make(map[string]string)
		}
		state.env[k] = v
	}
}

// Whether the current build target platform matches the given filter.
//
// Only Linux targets are supported. Steps for other operating systems are
// silently skipped.
func matchesBuildPlatform(platform string) bool {
	// TO DO: compare against the actual target platform from the build context.
	targetOS, _, _ := strings.Cut(platform, "/")
	return targetOS == "linux"
}
