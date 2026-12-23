package manifest

import (
	"github.com/cruciblehq/crux/codec"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/reference"
)

// Defines a service resource manifest.
//
// Service resources are backend components that provide functionality to other
// systems by exposing an API. They build their image from [Service.Stages].
type Service struct {

	// Build stages of the service's image.
	//
	// The last stage is the output stage, whose image the service runs.
	Stages Recipe `codec:"stages,omitempty"`

	// Declared parameters for this service.
	//
	// Lists configuration values the service accepts when it runs. Values are
	// bound through environment declarations.
	Schema *Schema `codec:"schema,omitempty"`

	// Interfaces asserted by this service.
	//
	// Each item names an interface the service claims to satisfy. The service
	// serves the ports each interface names, without declaring them. The
	// platform does not attempt to validate actual conformance.
	Implements []string `codec:"implements,omitempty"`

	// Ports the service serves besides those of the interfaces it implements.
	//
	// A port name an implemented interface already declares is an error.
	Ingress Ingress `codec:"ingress,omitempty"`

	// Dependencies of the service, by the local name the service reaches each
	// one by.
	//
	// The blueprint binds each dependency to a service. A dependency on an
	// interface is bound to a service that implements it, and a dependency
	// on a service is bound to that service.
	Requires map[string]Requirement `codec:"requires,omitempty"`

	// Interface contracts attached to an existing binding.
	//
	// Each item names an interface the service expects to bind to a logical
	// dependency established elsewhere through a [Service.Requires] entry.
	// The reference syntax matches [Requirement.Ref].
	Attaches []string `codec:"attaches,omitempty"`

	// Command to run when the container starts.
	//
	// Sets the entrypoint on the output image produced by the recipe. The
	// entrypoint is required for service resources since they are expected
	// to run as containers.
	Entrypoint []string `codec:"entrypoint,omitempty"`
}

// Encodes the service configuration to a format-independent map.
//
// The recipe stages, schema, entrypoint, and interface references are encoded
// in the canonical serialized format.
func (s *Service) Encode(c *codec.Codec) (any, error) {
	m := make(map[string]any)
	stages, err := s.Stages.encode(c)
	if err != nil {
		return nil, crex.Wrap(ErrInvalidService, err)
	}
	if stages != nil {
		m["stages"] = stages
	}
	if s.Schema != nil {
		schema, err := c.ToMap(s.Schema)
		if err != nil {
			return nil, crex.Wrap(ErrInvalidService, err)
		}
		if len(schema) > 0 {
			m["schema"] = schema
		}
	}
	if len(s.Entrypoint) > 0 {
		m["entrypoint"] = s.Entrypoint
	}
	if len(s.Implements) > 0 {
		m["implements"] = s.Implements
	}
	if err := s.encodeNetwork(c, m); err != nil {
		return nil, err
	}
	if len(s.Attaches) > 0 {
		m["attaches"] = s.Attaches
	}
	return m, nil
}

// Adds the service's ingress and dependencies to m, when it has any.
func (s *Service) encodeNetwork(c *codec.Codec, m map[string]any) error {
	if len(s.Ingress) > 0 {
		ingress, err := encodeEach(c, s.Ingress)
		if err != nil {
			return crex.Wrap(ErrInvalidService, err)
		}
		m["ingress"] = ingress
	}
	if len(s.Requires) > 0 {
		requires, err := encodeEach(c, s.Requires)
		if err != nil {
			return crex.Wrap(ErrInvalidService, err)
		}
		m["requires"] = requires
	}
	return nil
}

// Validates the service configuration.
//
// The entrypoint must be set, the interface references must be valid, the
// ingress and requirements must be valid, the schema must be valid when
// present, and the recipe must be valid.
func (s *Service) Validate() error {
	if len(s.Entrypoint) == 0 {
		return crex.Newf(ErrInvalidService, "the service has no entrypoint")
	}

	if err := validateAllInterfaceReferences(s.Implements, true); err != nil {
		return err
	}
	if err := s.Ingress.Validate(); err != nil {
		return crex.Wrap(ErrInvalidService, err)
	}
	if err := validateAllRequirements(s.Requires); err != nil {
		return err
	}
	if err := validateAllInterfaceReferences(s.Attaches, false); err != nil {
		return err
	}

	if s.Schema != nil {
		if err := s.Schema.Validate(); err != nil {
			return crex.Wrap(ErrInvalidService, err)
		}
	}

	if err := s.Stages.Validate(); err != nil {
		return crex.Wrap(ErrInvalidService, err)
	}
	return nil
}

// Validates each interface reference used by the service, on behalf of
// [Service.Validate].
//
// Each item must parse as an interface reference with a version. When exact
// is true, the version must be a single exact version.
func validateAllInterfaceReferences(items []string, exact bool) error {
	for _, item := range items {
		ref, err := reference.Parse(item, string(TypeInterface))
		if err != nil {
			return crex.Wrap(ErrInvalidService, err)
		}
		if ref.Version() == nil {
			return crex.Newf(ErrInvalidService, "interface reference %q has no version", item)
		}
		if exact && !ref.Version().IsExact() {
			return crex.Newf(ErrInvalidService, "interface reference %q must name an exact version, since the service implements it", item)
		}
	}
	return nil
}
