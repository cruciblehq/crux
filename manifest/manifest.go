package manifest

import (
	"github.com/cruciblehq/crux/codec"
	"github.com/cruciblehq/crux/crex"
)

// Defines a Crucible resource.
//
// A manifest specifies metadata about the resource and its type-specific
// configuration. The [Manifest.Config] field is polymorphic, its type being
// determined by [Resource.Type]. Each resource has its own configuration type.
type Manifest struct {

	// The manifest format's schema version.
	//
	// Determines how the rest of the manifest is interpreted. Currently
	// the only supported version is 0.
	Version int `codec:"version"`

	// Common metadata shared across all resource types.
	//
	// Includes the resource type, qualified name, and version. This is
	// required and must be valid for the manifest to be considered valid.
	Resource Resource `codec:"resource"`

	// Type-specific configuration.
	//
	// The concrete type depends on [Resource.Type]: [Runtime] for runtimes,
	// [Service] for services, [Widget] for widgets, etc.
	Config any `codec:"-"`
}

// Validates the manifest.
//
// The version must be 0. Resource metadata must be valid. Config must be
// present and match the resource type. The configuration is validated
// according to its concrete type.
func (m *Manifest) Validate() error {
	if m.Version != 0 {
		return crex.Newf(ErrInvalidManifest, "manifest version %d is not supported", m.Version)
	}

	if err := m.Resource.Validate(); err != nil {
		return crex.Wrap(ErrInvalidManifest, err)
	}

	if m.Config == nil {
		return crex.Newf(ErrInvalidManifest, "the manifest has no %s configuration", m.Resource.Type)
	}

	return m.validateConfig()
}

// Validates that Config matches the resource type and is internally valid.
//
// Checks that Config is the expected concrete type for the resource type. Then
// calls the configuration's Validate method to check its internal consistency.
func (m *Manifest) validateConfig() error {
	var match bool
	switch m.Resource.Type {
	case TypeMachine:
		_, match = m.Config.(*Machine)
	case TypeRuntime:
		_, match = m.Config.(*Runtime)
	case TypeService:
		_, match = m.Config.(*Service)
	case TypeInterface:
		_, match = m.Config.(*Interface)
	case TypeWidget:
		_, match = m.Config.(*Widget)
	case TypeTemplate:
		_, match = m.Config.(*Template)
	case TypeBlueprint:
		_, match = m.Config.(*Blueprint)
	default:
		return unknownResourceTypeError(ErrInvalidManifest, string(m.Resource.Type))
	}
	if !match {
		return crex.Newf(ErrInvalidManifest, "configuration type %T does not belong to resource type %q", m.Config, m.Resource.Type)
	}
	v, ok := m.Config.(codec.Validatable)
	if !ok {
		return crex.Newf(ErrInvalidManifest, "configuration type %T is not validatable", m.Config)
	}
	if err := v.Validate(); err != nil {
		return crex.Wrap(ErrInvalidManifest, err)
	}
	return nil
}

// Encodes the manifest to a serializable map.
//
// Implements [codec.Encodable]. [Manifest.Config] is merged into the base
// fields so that the output matches the flat canonical manifest format.
func (m *Manifest) Encode(c *codec.Codec) (any, error) {
	base, err := c.ToMap(m)
	if err != nil {
		return nil, crex.Wrap(ErrInvalidManifest, err)
	}

	cfg, err := encodeToMap(c, m.Config)
	if err != nil {
		return nil, crex.Wrap(ErrInvalidManifest, err)
	}

	merged, err := mergeMap(cfg, base)
	if err != nil {
		return nil, crex.Wrap(ErrInvalidManifest, err)
	}
	return merged, nil
}

// Decodes a raw parsed map into the manifest.
//
// Implements [codec.Decodable]. The common fields are decoded first to
// determine [Resource.Type]. The raw map is then decoded into the concrete
// configuration type for that resource.
func (m *Manifest) Decode(c *codec.Codec, raw any) error {
	src, ok := raw.(map[string]any)
	if !ok {
		return crex.Newf(ErrInvalidManifest, "the manifest is a %T where a map of fields is expected", raw)
	}
	if err := c.Field(src, m, "Version"); err != nil {
		return crex.Wrap(ErrInvalidManifest, err)
	}
	if err := c.Field(src, m, "Resource"); err != nil {
		return crex.Wrap(ErrInvalidManifest, err)
	}

	var target any
	switch m.Resource.Type {
	case TypeMachine:
		target = &Machine{}
	case TypeRuntime:
		target = &Runtime{}
	case TypeService:
		target = &Service{}
	case TypeInterface:
		target = &Interface{}
	case TypeWidget:
		target = &Widget{}
	case TypeTemplate:
		target = &Template{}
	case TypeBlueprint:
		target = &Blueprint{}
	default:
		return unknownResourceTypeError(ErrInvalidManifest, string(m.Resource.Type))
	}

	if err := c.FromMap(src, target); err != nil {
		return crex.Wrap(ErrInvalidManifest, err)
	}

	m.Config = target

	return nil
}
