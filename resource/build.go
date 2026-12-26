package resource

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest"
	"github.com/cruciblehq/crux/manifest/bundle"
	"github.com/cruciblehq/crux/reference"
	"github.com/cruciblehq/crux/registry"
	"github.com/cruciblehq/crux/resource/blueprint"
	"github.com/cruciblehq/crux/resource/recipe"
	"github.com/cruciblehq/crux/xos"
)

// Description of errors from checking a machine's build output.
const descBuildMachine = "cannot build machine"

// Holds the output of a successful [Build] call.
type BuildResult struct {
	Output   string             // Directory where the build artifacts were written.
	Manifest *manifest.Manifest // The fully resolved manifest used for the build.
}

// Where the image of a runtime or service is built and its sources are read.
type imageBuild struct {
	src     registry.Source                            // Registry access for pulling base images.
	dial    func(context.Context) (agent.Agent, error) // Connects to the agent that runs the build.
	workdir string                                     // Manifest directory, used as the root for resolving copy step sources.
}

// Compiles a resource according to its manifest.
//
// Dispatches to the matching type builder based on the manifest type, then
// writes the resolved manifest to the output directory alongside any type
// specific artifacts. dial connects to the agent that runs runtime and service
// builds, and is called only for them. workdir is the manifest directory; the
// local source paths in copy steps are resolved relative to it for runtime and
// service builds, and relative service paths for blueprint builds. env selects
// the blueprint environment and is ignored by other types. The caller creates
// the output directory.
func Build(ctx context.Context, m manifest.Manifest, src registry.Source, dial func(context.Context) (agent.Agent, error), workdir, env, output string) (*BuildResult, error) {
	if err := m.Validate(); err != nil {
		return nil, err
	}
	images := imageBuild{
		src:     src,
		dial:    dial,
		workdir: workdir,
	}
	switch m.Resource.Type {
	case manifest.TypeRuntime:
		return buildRuntime(ctx, &m, images, output)
	case manifest.TypeService:
		return buildService(ctx, &m, images, output)
	case manifest.TypeBlueprint:
		return buildBlueprint(ctx, &m, src, workdir, env, output)
	case manifest.TypeMachine:
		return buildMachine(&m, output)
	case manifest.TypeInterface:
		return buildInterface(&m, output)
	default:
		return nil, crex.Newf(ErrUnsupportedType, "resource type %q is not supported", m.Resource.Type)
	}
}

// Builds a runtime resource with b and writes its image and manifest to output.
//
// A runtime has no entrypoint, so the image keeps its final stage's entrypoint.
func buildRuntime(ctx context.Context, m *manifest.Manifest, b imageBuild, output string) (*BuildResult, error) {
	cfg, err := manifest.As[*manifest.Runtime](m)
	if err != nil {
		return nil, err
	}
	return b.build(ctx, m, cfg.Stages, nil, output)
}

// Builds a service resource with b and writes its image, with the service
// entrypoint, and manifest to output.
func buildService(ctx context.Context, m *manifest.Manifest, b imageBuild, output string) (*BuildResult, error) {
	cfg, err := manifest.As[*manifest.Service](m)
	if err != nil {
		return nil, err
	}
	return b.build(ctx, m, cfg.Stages, cfg.Entrypoint, output)
}

// Runs stages on the agent b.dial connects to, and writes the image, with
// entrypoint when it is not nil, and the manifest m to output.
//
// The image is an OCI tar archive.
func (b imageBuild) build(ctx context.Context, m *manifest.Manifest, stages manifest.Recipe, entrypoint []string, output string) (*BuildResult, error) {
	err := writeArtifact(output, manifest.ImageFile, func(w io.Writer) error {
		a, err := b.dial(ctx)
		if err != nil {
			return err
		}
		defer a.Close()
		return recipe.NewBuilder(b.src, b.workdir, a).Build(ctx, stages, entrypoint, w)
	})
	if err != nil {
		return nil, err
	}
	return writeResult(m, output)
}

// Builds a blueprint resource and writes its plan and manifest to output.
//
// A service named by a local project directory is planned from the bundle
// built in it ([bundledServices]).
func buildBlueprint(ctx context.Context, m *manifest.Manifest, src registry.Source, workdir, env, output string) (*BuildResult, error) {
	cfg, err := manifest.As[*manifest.Blueprint](m)
	if err != nil {
		return nil, err
	}
	cfg, err = bundledServices(cfg, workdir)
	if err != nil {
		return nil, err
	}
	builder, err := blueprint.NewBuilder(src, workdir, env, m.Resource, bundle.Compute{})
	if err != nil {
		return nil, err
	}
	err = writeArtifact(output, manifest.PlanFile, func(w io.Writer) error {
		return builder.Build(ctx, cfg, w)
	})
	if err != nil {
		return nil, err
	}
	return writeResult(m, output)
}

// Builds a machine resource from the files staged in output and writes its
// manifest there.
//
// Machines have no builder: their disk images are staged into the build
// directory before the build. The build checks that every architecture
// ([manifest.MachineArchs]) has one.
func buildMachine(m *manifest.Manifest, output string) (*BuildResult, error) {
	if _, err := manifest.As[*manifest.Machine](m); err != nil {
		return nil, err
	}
	for _, arch := range manifest.MachineArchs() {
		if err := checkStaged(output, manifest.MachineDiskFile(arch)); err != nil {
			return nil, err
		}
	}
	return writeResult(m, output)
}

// Checks that a machine's file name is staged in the build directory output.
func checkStaged(output, name string) error {
	_, err := os.Stat(filepath.Join(output, name))
	if errors.Is(err, fs.ErrNotExist) {
		return crex.From(err).
			Is(ErrBuildOutputNotFound).
			Description(descBuildMachine).
			Reason("the build directory has no %s", name).
			Recovery("Stage the disk images into the build directory, then build again.").
			Blame(crex.BlameUser).
			Err()
	}
	if err != nil {
		return crex.From(crex.Explain(err)).
			Description(descBuildMachine).
			Reason("%s in the build directory could not be read", name).
			Err()
	}
	return nil
}

// Builds an interface resource. Interfaces have no artifacts, so only the
// manifest is written to output.
func buildInterface(m *manifest.Manifest, output string) (*BuildResult, error) {
	if _, err := manifest.As[*manifest.Interface](m); err != nil {
		return nil, err
	}
	return writeResult(m, output)
}

// Returns a copy of cfg in which every service named by a local project
// directory names that project's bundle ([BundlePath]).
//
// Relative paths are resolved against workdir first. Services in a registry,
// and local files that are not directories, are kept as they are.
func bundledServices(cfg *manifest.Blueprint, workdir string) (*manifest.Blueprint, error) {
	out := *cfg
	out.Services = make([]manifest.ServiceRef, len(cfg.Services))
	for i, s := range cfg.Services {
		ref, err := reference.Parse(s.Ref.Ref, string(manifest.TypeService))
		if err != nil {
			return nil, crex.Wrapf(blueprint.ErrBuildPlan, err, "service %q", s.ID)
		}
		if ref.IsLocal() {
			if ref, err = bundledReference(ref.Resolve(workdir)); err != nil {
				return nil, crex.Wrapf(blueprint.ErrBuildPlan, err, "service %q", s.ID)
			}
			s.Ref.Ref = ref.String()
		}
		out.Services[i] = s
	}
	return &out, nil
}

// Returns ref, or the reference to the project's bundle when ref names a
// project directory.
func bundledReference(ref *reference.Reference) (*reference.Reference, error) {
	info, err := os.Stat(ref.LocalPath())
	if err != nil || !info.IsDir() {
		return ref, nil
	}
	id, err := reference.NewLocalIdentifier(ref.Type(), BundlePath(ref.LocalPath()))
	if err != nil {
		return nil, err
	}
	return reference.New(id, nil, ref.Digest())
}

// Writes the file name in dir with what write produces.
//
// The file appears only when write succeeds, and then replaces any earlier
// one. Errors from write are returned as they are.
func writeArtifact(dir, name string, write func(io.Writer) error) error {
	a, err := xos.CreateAtomic(dir, xos.DefaultFileMode)
	if err != nil {
		return outputError(dir, err)
	}
	defer a.Abort()
	if err := write(a); err != nil {
		return err
	}
	if err := a.Commit(filepath.Join(dir, name)); err != nil {
		return outputError(dir, err)
	}
	return nil
}

// Writes the resolved manifest to dir and returns the build result.
func writeResult(m *manifest.Manifest, dir string) (*BuildResult, error) {
	if err := WriteManifest(dir, m); err != nil {
		return nil, outputError(dir, err)
	}
	return &BuildResult{
		Output:   dir,
		Manifest: m,
	}, nil
}

// Returns the error for a failed write of build output to dir.
func outputError(dir string, err error) error {
	return crex.From(crex.Explain(err)).
		Is(ErrFileSystemOperation).
		Description("cannot write build output").
		Reason("build directory %s could not be written", dir).
		Err()
}
