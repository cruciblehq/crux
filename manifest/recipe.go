package manifest

import (
	"github.com/cruciblehq/crux/utils/codec"
	"github.com/cruciblehq/crux/utils/crex"
)

// Describes a build pipeline as one or more stages.
//
// A recipe is the build description shared by resource types that produce OCI
// images. It contains a list of stages, each with its own source image and
// build steps. The last stage in the list is the output stage, whose image
// is exported as the final build artifact. All preceding stages are transient.
type Recipe struct {

	// Build stages.
	//
	// Each stage is an independent build pipeline with its own source image and
	// steps. Stages run in declaration order. Artifacts produced by a stage can
	// be referenced from subsequent stages via the stage name in a copy source
	// (e.g. "builder:/app/bin"). The last stage is the output stage.
	Stages []Stage `codec:"stages,omitempty"`
}

// Validates the recipe.
//
// At least one stage is required to produce an output image. Named stages
// must have unique names and each stage must be structurally valid.
func (r *Recipe) Validate() error {
	if len(r.Stages) == 0 {
		return crex.Newf(ErrInvalidRecipe, "the recipe has no stages")
	}

	seen := make(map[string]bool, len(r.Stages))

	for i := range r.Stages {
		stage := &r.Stages[i]
		name := stage.Name

		if name != "" {
			if seen[name] {
				return crex.Newf(ErrInvalidRecipe, "stage name %q appears more than once", name)
			}
			seen[name] = true
		}

		if err := stage.Validate(); err != nil {
			if name != "" {
				return crex.AtName(crex.Wrap(ErrInvalidRecipe, err), "stage", name)
			}
			return crex.At(crex.Wrap(ErrInvalidRecipe, err), "stage", i+1)
		}
	}

	return nil
}

// Encodes the stages of a recipe.
//
// Each stage is encoded using [Stage.Encode], which produces a map with the
// stage fields in the canonical serialized format. The resulting list of maps
// is returned for inclusion in the parent resource's encoded configuration.
func (r *Recipe) encodeStages(c *codec.Codec) ([]any, error) {
	if len(r.Stages) == 0 {
		return nil, nil
	}
	stages := make([]any, len(r.Stages))
	for i := range r.Stages {
		enc, err := r.Stages[i].Encode(c)
		if err != nil {
			return nil, crex.At(crex.Wrap(ErrInvalidRecipe, err), "stage", i+1)
		}
		stages[i] = enc
	}
	return stages, nil
}

// Returns the output stage.
//
// The output stage is the last stage in the recipe. Its image is exported
// as the final build artifact. Returns nil when the recipe has no stages.
func (r *Recipe) OutputStage() *Stage {
	if len(r.Stages) == 0 {
		return nil
	}
	return &r.Stages[len(r.Stages)-1]
}
