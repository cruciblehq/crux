package manifest

import (
	"github.com/cruciblehq/crux/codec"
	"github.com/cruciblehq/crux/crex"
)

// Reusable base image built from a recipe.
//
// A runtime wraps external OCI images and applies additional setup (installing
// packages, copying configuration files, setting environment variables, etc.)
// to produce a base that service resources build on top of. The main difference
// between runtimes and services is that runtimes do not have an entrypoint
// since they are not expected to run as containers.
type Runtime struct {

	// Build stages of the runtime's image.
	//
	// The last stage is the output stage, whose image services build on.
	Stages Recipe `codec:"stages,omitempty"`

	// Declared parameters for this runtime.
	//
	// Lists configuration values the runtime accepts at build time. Values are
	// bound through environment declarations.
	Schema *Schema `codec:"schema,omitempty"`
}

// Encodes the runtime configuration to a format-independent map.
//
// The schema and recipe stages are encoded in the canonical serialized format.
func (r *Runtime) Encode(c *codec.Codec) (any, error) {
	m := make(map[string]any)
	stages, err := r.Stages.encode(c)
	if err != nil {
		return nil, crex.Wrap(ErrInvalidRuntime, err)
	}
	if stages != nil {
		m["stages"] = stages
	}
	if r.Schema != nil {
		sm, err := c.ToMap(r.Schema)
		if err != nil {
			return nil, crex.Wrap(ErrInvalidRuntime, err)
		}
		if len(sm) > 0 {
			m["schema"] = sm
		}
	}
	return m, nil
}

// Validates the runtime configuration.
func (r *Runtime) Validate() error {
	if r.Schema != nil {
		if err := r.Schema.Validate(); err != nil {
			return crex.Wrap(ErrInvalidRuntime, err)
		}
	}

	if err := r.Stages.Validate(); err != nil {
		return crex.Wrap(ErrInvalidRuntime, err)
	}
	return nil
}
