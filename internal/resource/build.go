package resource

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/cruciblehq/crux/crux/resource/blueprint"
	"github.com/cruciblehq/crux/crux/resource/runtime"
	"github.com/cruciblehq/crux/crux/resource/service"
	"github.com/cruciblehq/crux/crux/resource/widget"
	"github.com/cruciblehq/crux/spec/manifest"
	"github.com/cruciblehq/crux/spec/reference"
	"github.com/cruciblehq/crux/spec/registry"
	"github.com/cruciblehq/crux/utils/crex"
	"github.com/cruciblehq/crux/utils/file"
)

const descBuildMachine = "cannot build machine"

// Holds the output of a successful [Build] call.
type BuildResult struct {
	Output   string             // Directory where the build artifacts were written.
	Manifest *manifest.Manifest // The fully resolved manifest used for the build.
}

// Compiles a resource according to its manifest.
//
// Dispatches to the matching type builder based on the manifest type, then
// writes the resolved manifest to the output directory alongside any type
// specific artifacts. workdir is the manifest directory; the local source
// paths in copy steps are resolved relative to it for runtime and service
// builds, and relative service paths for blueprint builds. env selects the
// blueprint environment and is ignored by other types.
// The caller creates the output directory.
func Build(ctx context.Context, m manifest.Manifest, src registry.Source, workdir, env, output string) (*BuildResult, error) {
	switch m.Resource.Type {
	case manifest.TypeRuntime:
		return buildRuntime(ctx, &m, src, workdir, output)
	case manifest.TypeService:
		return buildService(ctx, &m, src, workdir, output)
	case manifest.TypeWidget:
		return buildWidget(ctx, &m, output)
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

// Builds a runtime resource and writes its image and manifest to output.
func buildRuntime(ctx context.Context, m *manifest.Manifest, src registry.Source, workdir, output string) (*BuildResult, error) {
	cfg, err := manifest.As[*manifest.Runtime](m)
	if err != nil {
		return nil, err
	}
	err = writeArtifact(output, manifest.ImageFile, func(w io.Writer) error {
		return runtime.NewBuilder(src, workdir).Build(ctx, cfg, w)
	})
	if err != nil {
		return nil, err
	}
	return writeResult(m, output)
}

// Builds a service resource and writes its image and manifest to output.
func buildService(ctx context.Context, m *manifest.Manifest, src registry.Source, workdir, output string) (*BuildResult, error) {
	cfg, err := manifest.As[*manifest.Service](m)
	if err != nil {
		return nil, err
	}
	err = writeArtifact(output, manifest.ImageFile, func(w io.Writer) error {
		return service.NewBuilder(src, workdir).Build(ctx, cfg, w)
	})
	if err != nil {
		return nil, err
	}
	return writeResult(m, output)
}

// Builds a widget resource and writes the resolved manifest to output.
func buildWidget(ctx context.Context, m *manifest.Manifest, output string) (*BuildResult, error) {
	cfg, err := manifest.As[*manifest.Widget](m)
	if err != nil {
		return nil, err
	}
	if _, err := widget.NewBuilder().Build(ctx, cfg, output); err != nil {
		return nil, err
	}
	return writeResult(m, output)
}

// Builds a blueprint resource and writes its plan and manifest to output.
//
// A service named by a local project directory is planned from the package
// archive built in it ([packagedServices]).
func buildBlueprint(ctx context.Context, m *manifest.Manifest, src registry.Source, workdir, env, output string) (*BuildResult, error) {
	cfg, err := manifest.As[*manifest.Blueprint](m)
	if err != nil {
		return nil, err
	}
	cfg, err = packagedServices(cfg, workdir)
	if err != nil {
		return nil, err
	}
	err = writeArtifact(output, manifest.PlanFile, func(w io.Writer) error {
		return blueprint.NewBuilder(src, workdir, env, m.Resource, manifest.Compute{}).Build(ctx, cfg, w)
	})
	if err != nil {
		return nil, err
	}
	return writeResult(m, output)
}

// Builds a machine resource from the files staged in output and writes its
// manifest there.
//
// Machines have no builder: their disk images and agents are staged into the
// build directory before the build. The build checks that every architecture
// has both ([manifest.MachineArchs]), and that every agent was built from the
// clean cruxd revision the manifest names.
func buildMachine(m *manifest.Manifest, output string) (*BuildResult, error) {
	cfg, err := manifest.As[*manifest.Machine](m)
	if err != nil {
		return nil, err
	}
	for _, arch := range manifest.MachineArchs() {
		for _, name := range []string{manifest.MachineDiskFile(arch), manifest.MachineAgentFile(arch)} {
			if err := checkStaged(output, name); err != nil {
				return nil, err
			}
		}
		if err := checkAgent(filepath.Join(output, manifest.MachineAgentFile(arch)), cfg.Agent); err != nil {
			return nil, err
		}
	}
	return writeResult(m, output)
}

// Checks that the file name of a machine is staged in the build directory output.
func checkStaged(output, name string) error {
	_, err := os.Stat(filepath.Join(output, name))
	if errors.Is(err, fs.ErrNotExist) {
		return crex.From(err).
			Is(ErrBuildOutputNotFound).
			Description(descBuildMachine).
			Reason("the build directory has no %s", name).
			Recovery("Stage the disk images and agents into the build directory, then build again.").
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

// Checks that the agent binary at path was built from a clean checkout of
// cruxd at revision expected.
func checkAgent(path, expected string) error {
	recovery := fmt.Sprintf("Build cruxd from revision %s for every architecture, without uncommitted changes, then build again.", expected)
	revision, modified, err := binaryRevision(path)
	if err != nil {
		return crex.From(err).
			Description(descBuildMachine).
			Reason("%s holds no cruxd revision", filepath.Base(path)).
			Recovery(recovery).
			Blame(crex.BlameUser).
			Err()
	}
	if revision != expected {
		return crex.Fail(ErrInvalidAgentBinary).
			Description(descBuildMachine).
			Reason("%s was built from revision %s where %s is expected", filepath.Base(path), revision, expected).
			Recovery(recovery).
			Blame(crex.BlameUser).
			Err()
	}
	if modified {
		return crex.Fail(ErrInvalidAgentBinary).
			Description(descBuildMachine).
			Reason("%s was built from a checkout with uncommitted changes", filepath.Base(path)).
			Recovery(recovery).
			Blame(crex.BlameUser).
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
// directory names the package archive of that project ([PackagePath]).
//
// Relative paths are resolved against workdir first. Services in a registry,
// and local files that are not directories, are kept as they are.
func packagedServices(cfg *manifest.Blueprint, workdir string) (*manifest.Blueprint, error) {
	out := *cfg
	out.Services = make([]manifest.Ref, len(cfg.Services))
	for i, s := range cfg.Services {
		ref, err := reference.Parse(s.Ref, string(manifest.TypeService))
		if err != nil {
			return nil, crex.Wrapf(blueprint.ErrBuildPlan, err, "service %q", s.ID)
		}
		if ref.IsLocal() {
			if ref, err = packagedReference(ref.Resolve(workdir)); err != nil {
				return nil, crex.Wrapf(blueprint.ErrBuildPlan, err, "service %q", s.ID)
			}
			s.Ref = ref.String()
		}
		out.Services[i] = s
	}
	return &out, nil
}

// Returns ref, or the reference to the package archive of the project when
// ref names a project directory.
func packagedReference(ref *reference.Reference) (*reference.Reference, error) {
	info, err := os.Stat(ref.LocalPath())
	if err != nil || !info.IsDir() {
		return ref, nil
	}
	id, err := reference.NewLocalIdentifier(ref.Type(), PackagePath(ref.LocalPath()))
	if err != nil {
		return nil, err
	}
	return reference.New(id, "", ref.Digest())
}

// Writes the file name in dir with what write produces.
//
// The file appears only when write succeeds, and then replaces any earlier
// one. Errors from write are returned as they are.
func writeArtifact(dir, name string, write func(io.Writer) error) error {
	a, err := file.CreateAtomic(dir, file.DefaultFileMode)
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
		Reason("the build directory %s could not be written", dir).
		Err()
}
