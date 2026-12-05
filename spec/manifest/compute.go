package manifest

import (
	"github.com/cruciblehq/utils-go/codec"
	"github.com/cruciblehq/utils-go/crex"
)

// Identifies a compute provider.
//
// Each value names a provider that the client uses to provision compute and
// connect to the instance on it.
type ComputeType string

// Supported compute provider types.
const (
	ComputeTypeAWS   ComputeType = "aws"   // AWS EC2 provider.
	ComputeTypeLocal ComputeType = "local" // Local provider.
)

// Describes one compute of the plan: capacity a provider allocates.
//
// An instance is booted from a machine onto the compute and runs cruxd and the
// slices placed on the compute. The provider type determines the configuration
// fields required to provision the compute and connect to its instance.
type Compute struct {

	// Provider type.
	//
	// Determines the type of [Compute.Config], which holds the configuration
	// fields specific to that provider. Currently supported providers are
	// [ComputeTypeAWS] for AWS EC2 and [ComputeTypeLocal].
	Type ComputeType `codec:"type"`

	// Configuration specific to the provider.
	//
	// The concrete type depends on [Compute.Type]: [*ComputeAWS] for "aws",
	// [*ComputeLocal] for "local".
	Config any `codec:"-"`
}

// Validates the compute entry.
//
// The provider type is not checked here; [Compute.Decode] rejects unknown
// types. The configuration in [Compute.Config] must be present, since the
// provider type implies required fields. It must implement
// [codec.Validatable] and is checked by its own Validate method.
func (c *Compute) Validate() error {
	if c.Config == nil {
		return crex.Newf(ErrInvalidCompute, "the compute has no provider")
	}
	v, ok := c.Config.(codec.Validatable)
	if !ok {
		return crex.Newf(ErrInvalidCompute, "config type %T is not validatable", c.Config)
	}
	if err := v.Validate(); err != nil {
		return err
	}
	return nil
}

// Decodes a raw parsed map into the compute entry.
//
// Reads the provider type first, then decodes the remaining fields into the
// concrete configuration type for that provider.
func (c *Compute) Decode(cd *codec.Codec, raw any) error {
	src, ok := raw.(map[string]any)
	if !ok {
		return crex.Newf(ErrInvalidCompute, "the compute is a %T where a map of fields is expected", raw)
	}
	if err := cd.Field(src, c, "Type"); err != nil {
		return crex.Wrap(ErrInvalidCompute, err)
	}
	var target any
	switch c.Type {
	case ComputeTypeAWS:
		target = &ComputeAWS{}
	case ComputeTypeLocal:
		target = &ComputeLocal{}
	default:
		return crex.Newf(ErrInvalidCompute, "compute provider %q is not one of %s or %s", c.Type, ComputeTypeAWS, ComputeTypeLocal)
	}
	if err := cd.FromMap(src, target); err != nil {
		return crex.Wrap(ErrInvalidCompute, err)
	}
	c.Config = target
	return nil
}

// Encodes the compute entry to a serializable map.
//
// Merges the provider configuration fields with the provider type key into a
// single flat map.
func (c *Compute) Encode(cd *codec.Codec) (any, error) {
	var cfg map[string]any
	if c.Config == nil {
		cfg = map[string]any{"type": c.Type}
	} else {
		var err error
		cfg, err = encodeToMap(cd, c.Config)
		if err != nil {
			return nil, crex.Wrap(ErrInvalidCompute, err)
		}
		cfg["type"] = c.Type
	}
	return cfg, nil
}
