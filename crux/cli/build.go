package cli

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"

	"github.com/cruciblehq/crux/crux/resource"
	"github.com/cruciblehq/crux/spec/agent"
	"github.com/cruciblehq/crux/spec/manifest"
	"github.com/cruciblehq/crux/spec/registry"
	"github.com/cruciblehq/crux/utils/crex"
	"github.com/cruciblehq/crux/utils/file"
	"github.com/cruciblehq/crux/utils/watch"
)

// Represents the 'crux build' command.
type BuildCmd struct {
	Watch       bool   `short:"w" help:"Watch for changes and rebuild automatically."`
	Registry    string `help:"Registry to fetch resources from (default: the one set with 'crux registry use')."`
	Environment string `short:"e" help:"Blueprint environment to build against." default:""`
}

const descBuildResource = "cannot build resource"

// Recovery from a manifest that breaks a rule.
const recoveryManifest = "Fix crucible.yaml, then try again."

// Performs an initial build, and if the Watch flag is set, enters watch mode.
func (c *BuildCmd) Run(ctx context.Context) error {

	slog.Info("building resource...", "watch", c.Watch)

	src, err := openRegistrySource(c.Registry)
	if err != nil {
		return crex.From(err).
			Description(descBuildResource).
			Err()
	}

	// Build first (don't wait for changes)
	result, err := c.build(ctx, src)
	if err != nil {
		return crex.From(err).
			Description(descBuildResource).
			Err()
	}

	slog.Info("build completed successfully", "output", result.Output)

	// Watch mode
	if c.Watch {
		slog.Info("watching for changes (CTRL+C to exit)...")
		return c.watchAndRebuild(ctx, src)
	}

	return nil
}

// Watches for file changes and triggers rebuilds.
//
// Sets up a recursive file watcher on the current directory, listening for any
// changes. When a file change is detected, it triggers a rebuild, and logs the
// error of a rebuild that fails. The function continues to watch for changes
// until the provided context is canceled, which is how watch mode ends, so it
// then returns nil.
func (c *BuildCmd) watchAndRebuild(ctx context.Context, src registry.Source) error {
	rebuild := func(we *watch.Event) error {
		return c.rebuild(ctx, src, we)
	}
	if _, err := watch.WatchRecursive(RootCmd.Context, rebuild); err != nil {
		return crex.From(err).
			Description("cannot watch for changes").
			Recovery("Run the command again without watch mode.").
			Err()
	}
	<-ctx.Done()
	return nil
}

// Builds the resource again after the change we.
//
// A build that fails is logged and not returned, so watching goes on. Returns
// the error of ctx once it ends.
func (c *BuildCmd) rebuild(ctx context.Context, src registry.Source, we *watch.Event) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	slog.Info("change detected, rebuilding...", "file", we.Path)
	if _, err := c.build(ctx, src); err != nil {
		crex.LogError(slog.Default(), crex.From(err).
			Description(descBuildResource).
			Err())
		return nil
	}
	slog.Info("rebuild completed successfully")
	return nil
}

// Reads the manifest, builds the resource into the build directory, and
// packs it into the package archive.
func (c *BuildCmd) build(ctx context.Context, src registry.Source) (*resource.BuildResult, error) {
	man, err := readProjectManifest()
	if err != nil {
		return nil, err
	}

	output := resource.BuildDir(RootCmd.Context)
	if err := os.MkdirAll(output, file.DefaultDirMode); err != nil {
		return nil, crex.From(crex.Explain(err)).
			Is(resource.ErrFileSystemOperation).
			Description("cannot prepare build output").
			Reason("the build directory %s could not be created", output).
			Err()
	}

	result, err := resource.Build(ctx, *man, src, RootCmd.Context, c.Environment, output)
	if err != nil {
		return nil, buildError(err)
	}

	pkg := resource.PackagePath(RootCmd.Context)
	if _, err := resource.Pack(ctx, output, pkg); err != nil {
		return nil, err
	}
	slog.Info("package created", "path", pkg)

	return result, nil
}

// Adds to err, a failure to build the resource, what the user can do about it.
//
// A type crux cannot build and a refusal of a registry are the user's fault.
// An agent that does not serve a request of the build is older than crux, and
// resetting the local instance updates it.
func buildError(err error) error {
	if errors.Is(err, resource.ErrUnsupportedType) {
		return crex.From(err).
			Recovery("Set resource.type in crucible.yaml to a type crux can build.").
			Blame(crex.BlameUser).
			Err()
	}
	if errors.Is(err, agent.ErrEndpointNotFound) {
		return crex.From(err).
			Recovery(recoveryUpdateLocal).
			Err()
	}
	return blameUserForRefusal(err)
}

// Reads and validates the manifest of the project in the directory set by -C.
//
// The manifest is the user's, so a missing manifest, and one that does not
// decode or breaks a rule, are the user's fault. The reason is the rule it
// breaks.
func readProjectManifest() (*manifest.Manifest, error) {
	man, err := resource.ReadManifest(RootCmd.Context)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, crex.From(err).
			Description("no manifest found").
			Recovery("Run this command from a directory that holds a crucible.yaml.").
			Blame(crex.BlameUser).
			Err()
	}
	if err == nil {
		err = man.Validate()
	}
	if errors.Is(err, manifest.ErrInvalidManifest) {
		return nil, crex.From(err).
			Description("invalid manifest").
			Recovery(recoveryManifest).
			Blame(crex.BlameUser).
			Err()
	}
	if err != nil {
		return nil, err
	}
	return man, nil
}
