package recipe

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/archive"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest"
	"github.com/cruciblehq/crux/xexec"
)

// Shell used to execute a Run step when neither the step nor the stage
// specifies one.
const defaultShell = "/bin/sh"

// Executes a single step, dispatching to the appropriate handler.
//
// A step restricted to another platform is skipped. Any other step is logged
// on one line before it runs. Run steps invoke the command in the container.
// Copy steps apply a tar archive of local files, directories, or of files
// exported from a prior stage, to the container. Unpack steps extract a local
// archive into the container. Standalone modifier steps update the persistent
// stage state and optionally update the image configuration. Platform groups
// recurse over their children.
func (b *Builder) executeStep(ctx context.Context, ctr agent.ContainerID, step *manifest.Step, state *stageState, stageImages map[string]agent.ImageID) error {
	if step.Platform != "" && !matchesBuildPlatform(step.Platform) {
		return nil
	}
	slog.Info(fmt.Sprintf("%s %s", stepLabel(state.name, step), stepText(step)))

	if step.Platform != "" && len(step.Steps) > 0 {
		return b.executePlatformGroup(ctx, ctr, step, state, stageImages)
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

// Executes a platform-scoped group of steps, whose platform matches the build.
//
// Group-level modifier fields are applied to the persistent stage state before
// the children are executed.
func (b *Builder) executePlatformGroup(ctx context.Context, ctr agent.ContainerID, step *manifest.Step, state *stageState, stageImages map[string]agent.ImageID) error {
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
// container's writable snapshot. The output is logged as [stepOutput] describes.
func (b *Builder) runStep(ctx context.Context, ctr agent.ContainerID, step *manifest.Step, state *stageState) error {
	if err := b.agent.StartContainer(ctx, ctr); err != nil {
		return err
	}
	defer b.agent.StopContainer(context.WithoutCancel(ctx), ctr)

	var out stepOutput
	code, err := b.agent.ExecContainer(ctx, ctr,
		out.writer(logStreamStdout),
		out.writer(logStreamStderr),
		step.Run,
		execOptions(step, state))
	if err != nil {
		return err
	}
	if code != 0 {
		out.logAllErrors(ctx)
		return crex.Newf(ErrStepFailed, "command exited with code %d", code)
	}
	return nil
}

// Returns the options a Run step's command executes with: state's shell,
// environment, workdir, and user, overridden by those step sets.
func execOptions(step *manifest.Step, state *stageState) agent.ExecOptions {
	env := make(map[string]string, len(state.env)+len(step.Env))
	maps.Copy(env, state.env)
	maps.Copy(env, step.Env)
	return agent.ExecOptions{
		Shell:   cmp.Or(step.Shell, state.shell, defaultShell),
		Env:     env,
		Workdir: cmp.Or(step.Workdir, state.workdir),
		User:    cmp.Or(step.User, state.user),
	}
}

// Executes a Copy step by applying a tar archive to the container.
//
// For local copies the source path is resolved relative to the manifest
// directory. For cross-stage copies (src of the form "stageName:/path")
// the source is extracted from the named stage's committed image. A destination
// of "." places the copy in the current workdir, or the image root when no
// workdir is set, under the source's name.
func (b *Builder) copyStep(ctx context.Context, ctr agent.ContainerID, step *manifest.Step, state *stageState, stageImages map[string]agent.ImageID) error {
	src, dest, ok := strings.Cut(step.Copy, " ")
	if !ok {
		return crex.Newf(ErrBuild, "malformed copy step %q, expected \"src dest\"", step.Copy)
	}

	stageName, srcPath, crossStage := strings.Cut(src, ":")
	if !crossStage {
		srcPath = filepath.ToSlash(src)
	}
	if dest == "." || dest == "" {
		dest = path.Join(cmp.Or(step.Workdir, state.workdir, "/"), path.Base(srcPath))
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
	if dest == "." || dest == "" {
		dest = cmp.Or(step.Workdir, state.workdir, "/")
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
	srcPath, err := b.stagePath(ctx, stageName, stageRef, srcPath)
	if err != nil {
		return err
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

// Returns srcPath as an absolute path in img, the image of the stage named
// stageName.
//
// A relative srcPath is relative to the image's working directory, or to
// its root when the image sets none.
func (b *Builder) stagePath(ctx context.Context, stageName string, img agent.ImageID, srcPath string) (string, error) {
	if path.IsAbs(srcPath) {
		return srcPath, nil
	}
	cfg, err := b.agent.ReadImageConfig(ctx, img)
	if err != nil {
		return "", crex.Wrapf(ErrBuild, err, "read image configuration of stage %q", stageName)
	}
	return path.Join(cmp.Or(cfg.WorkingDir, "/"), srcPath), nil
}

// Applies a standalone modifier step.
//
// Updates the persistent stage state and, for fields visible in the final
// image (Env, Workdir, User), updates the image configuration as well. Shell
// changes apply only during the build and are not reflected in the image
// configuration.
func (b *Builder) applyModifierStep(ctx context.Context, ctr agent.ContainerID, step *manifest.Step, state *stageState) error {
	applyStateModifiers(state, step)

	if step.Workdir == "" && step.User == "" && len(step.Env) == 0 {
		return nil
	}

	cfg, err := b.agent.ReadContainerImageConfig(ctx, ctr)
	if err != nil {
		return crex.Wrapf(ErrBuild, err, "read image configuration")
	}
	applyConfigModifiers(&cfg, step)
	if err := b.agent.UpdateContainerImageConfig(ctx, ctr, cfg); err != nil {
		return crex.Wrapf(ErrBuild, err, "write image configuration")
	}
	return nil
}

// Applies the modifier fields of step that the final image keeps (workdir,
// user, and environment variables) to cfg.
//
// The variables of step are added sorted by name, so the same step always
// gives the same configuration.
func applyConfigModifiers(cfg *agent.ImageConfig, step *manifest.Step) {
	if step.Workdir != "" {
		cfg.WorkingDir = step.Workdir
	}
	if step.User != "" {
		cfg.User = step.User
	}
	if len(step.Env) > 0 {
		cfg.Env = xexec.MergeEnv(cfg.Env, xexec.EnvList(step.Env))
	}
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
