package resource

import (
	"context"
	"io"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/manifest"
	"github.com/cruciblehq/crux/registry"
	"github.com/cruciblehq/crux/resource/recipe"
)

// Where a runtime's or service's image is built and its sources are read.
type imageBuild struct {
	src     registry.Source                            // Registry access for pulling base images.
	dial    func(context.Context) (agent.Agent, error) // Connects to the agent that runs the build.
	workdir string                                     // Manifest directory, used as the root for resolving copy step sources.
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
