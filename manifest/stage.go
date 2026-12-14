package manifest

import (
	"github.com/cruciblehq/crux/utils/codec"
	"github.com/cruciblehq/crux/utils/crex"
)

// A build stage in a recipe.
//
// Each stage is an independent build pipeline with its own source image and
// steps. Named stages can be referenced from subsequent stages (e.g., a stage
// named "builder" can be referenced as a source in later stages with a path
// like "builder:/app/bin"). The last stage in a recipe is the output stage;
// its image is exported as the final build artifact. All preceding stages are
// transient and exist only to produce intermediary artifacts. When Platform
// is set, the stage only runs for the matching target platform. Steps within
// such a stage cannot use [Step.Platform] since the platform is already fixed
// for the entire stage.
type Stage struct {

	// Identifies the stage for cross-stage references.
	//
	// When set, must be unique across all stages in the recipe. Used as the
	// prefix in copy source paths (e.g. "builder:/path"). Stages that do not
	// need to be referenced by other stages can omit the name.
	Name string `codec:"name,omitempty"`

	// Restricts this stage to a specific target platform.
	//
	// When set, the stage is only built when the target platform matches. The
	// format is "os/arch" (e.g. "linux/arm64"). Steps within such a stage
	// cannot use [Step.Platform].
	Platform string `codec:"platform,omitempty"`

	// Base image for this stage.
	//
	// A Crucible resource reference string (e.g. "crucible/runtime 0.1.0").
	// When empty, the stage starts from an empty filesystem (scratch).
	From string `codec:"from,omitempty"`

	// Arguments for the base image reference.
	//
	// Maps parameter names to string values for the base image resource. Must
	// not be set when [Stage.From] is empty. Each key must be a valid name.
	Args Args `codec:"args,omitempty"`

	// Ordered build steps for this stage.
	//
	// Each step is executed sequentially in the stage's container. Steps can
	// reference artifacts from previous stages using the stage name as a
	// prefix in copy sources (e.g. "builder:/app/bin"). When the stage has
	// a platform selector, steps cannot use [Step.Platform].
	Steps []Step `codec:"steps,omitempty"`
}

// Validates the stage.
//
// The name, when set, must be a valid name, and the platform, when set, must
// be a valid os/arch selector. Args must not be set when [Stage.From] is empty;
// an empty From indicates a scratch stage. Arg keys must be valid names. Each
// step is validated recursively with positional context. When
// [Stage.Platform] is set, steps cannot use [Step.Platform].
func (s *Stage) Validate() error {
	if s.Name != "" {
		if err := validateStageName(s.Name); err != nil {
			return crex.Wrap(ErrInvalidStage, err)
		}
	}

	if s.Platform != "" {
		if err := validatePlatform(s.Platform); err != nil {
			return crex.Wrap(ErrInvalidStage, err)
		}
	}

	if len(s.Args) > 0 && s.From == "" {
		return crex.Newf(ErrInvalidStage, "the stage has args but no base image to pass them to")
	}
	if err := s.Args.Validate(); err != nil {
		return crex.Wrap(ErrInvalidStage, err)
	}

	for i := range s.Steps {
		if err := s.validateStep(i); err != nil {
			return err
		}
	}

	return nil
}

// Validates a single step by index.
//
// When the stage has a platform selector, steps cannot use [Step.Platform].
// Validation errors are wrapped with the step index for context.
func (s *Stage) validateStep(i int) error {
	if s.Platform != "" && stepUsesPlatform(&s.Steps[i]) {
		return crex.At(crex.Newf(ErrInvalidStage, "the step sets a platform inside a stage that already has one"), "step", i+1)
	}
	if err := s.Steps[i].Validate(); err != nil {
		return crex.At(crex.Wrap(ErrInvalidStage, err), "step", i+1)
	}
	return nil
}

// Whether a step or any of its children use the platform field.
func stepUsesPlatform(s *Step) bool {
	if s.Platform != "" {
		return true
	}
	for i := range s.Steps {
		if stepUsesPlatform(&s.Steps[i]) {
			return true
		}
	}
	return false
}

// Encodes the stage to a format-independent value.
func (s *Stage) Encode(c *codec.Codec) (any, error) {
	m := make(map[string]any)
	if s.Name != "" {
		m["name"] = s.Name
	}
	if s.Platform != "" {
		m["platform"] = s.Platform
	}
	if s.From != "" {
		m["from"] = s.From
	}
	if len(s.Args) > 0 {
		m["args"] = s.Args
	}
	if len(s.Steps) > 0 {
		steps := make([]any, len(s.Steps))
		for i := range s.Steps {
			sm, err := c.ToMap(&s.Steps[i])
			if err != nil {
				return nil, crex.At(crex.Wrap(ErrInvalidStage, err), "step", i+1)
			}
			steps[i] = sm
		}
		m["steps"] = steps
	}
	return m, nil
}

// Decodes the stage from a raw parsed map.
func (s *Stage) Decode(c *codec.Codec, raw any) error {
	src, ok := raw.(map[string]any)
	if !ok {
		return crex.Newf(ErrInvalidStage, "the stage is a %T where a map of fields is expected", raw)
	}
	if err := c.Field(src, s, "Name"); err != nil {
		return crex.Wrap(ErrInvalidStage, err)
	}
	if err := c.Field(src, s, "Platform"); err != nil {
		return crex.Wrap(ErrInvalidStage, err)
	}
	if err := c.Field(src, s, "From"); err != nil {
		return crex.Wrap(ErrInvalidStage, err)
	}
	if err := c.Field(src, s, "Args"); err != nil {
		return crex.Wrap(ErrInvalidStage, err)
	}
	if err := c.Field(src, s, "Steps"); err != nil {
		return crex.Wrap(ErrInvalidStage, err)
	}
	return nil
}
