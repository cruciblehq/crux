package manifest

import (
	"github.com/cruciblehq/crux/codec"
	"github.com/cruciblehq/crux/crex"
)

// Build pipeline of an OCI image, as a list of stages.
//
// A recipe is the build description shared by resource types that produce OCI
// images. Each stage has its own source image and build steps. Stages run in
// declaration order, and a stage can copy from an earlier one by its name
// (e.g. "builder:/app/bin"). The last stage is the output stage, whose image
// is exported as the final build artifact. All preceding stages are transient.
type Recipe []Stage

// Validates the recipe.
//
// At least one stage is required to produce an output image. Named stages
// must have unique names and each stage must be structurally valid.
func (r Recipe) Validate() error {
	if len(r) == 0 {
		return crex.Newf(ErrInvalidRecipe, "the recipe has no stages")
	}

	seen := make(map[string]bool, len(r))

	for i := range r {
		stage := &r[i]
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
func (r Recipe) encode(c *codec.Codec) ([]any, error) {
	if len(r) == 0 {
		return nil, nil
	}
	stages := make([]any, len(r))
	for i := range r {
		enc, err := r[i].Encode(c)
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
func (r Recipe) OutputStage() *Stage {
	if len(r) == 0 {
		return nil
	}
	return &r[len(r)-1]
}
