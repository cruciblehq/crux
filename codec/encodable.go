package codec

import (
	"encoding/json"
	"reflect"

	"github.com/go-viper/mapstructure/v2"
	"gopkg.in/yaml.v3"

	"github.com/cruciblehq/crux/crex"
)

// Implemented by types that need custom encoding logic.
//
// When the value passed to [Codec.Encode] implements this interface, the codec
// delegates to Encode instead of using the default encode algorithm. Nested
// values are not checked. The returned value must be a map, slice, or scalar
// that the format encoder (JSON/YAML) can serialize.
type Encodable interface {

	// Encodes the receiver to a format-independent value.
	//
	// The given Codec carries the active tag namespace and should be used for
	// any nested [Codec.ToMap] or [Codec.Encode] calls. The returned value is
	// passed directly to the format serializer. Typical return types are
	// map[string]any for struct-like data, []any for lists, or a primitive.
	// Returning an error aborts the outer [Codec.Encode] call.
	Encode(c *Codec) (any, error)
}

// Converts v to bytes in the given format.
//
// If v implements [Encodable], its Encode method provides the serializable
// representation. Otherwise v is converted via [Codec.ToMap]. The resulting
// value is then serialized to the requested format.
func (c *Codec) Encode(v any, f Format) ([]byte, error) {
	var raw any
	var err error
	if enc, ok := v.(Encodable); ok {
		raw, err = enc.Encode(c)
	} else {
		raw, err = c.ToMap(v)
	}
	if err != nil {
		return nil, err
	}
	return encodeValue(raw, f)
}

// Converts a struct to a map[string]any.
//
// Field names are determined by the codec's struct tag. Anonymous embedded
// structs are flattened into the parent map.
func (c *Codec) ToMap(v any) (map[string]any, error) {
	var m map[string]any
	d, err := mapstructure.NewDecoder(&mapstructure.DecoderConfig{
		TagName: c.tag,
		Result:  &m,
		Squash:  true,
		Deep:    true,
	})
	if err != nil {
		return nil, crex.From(err).
			Reason("a map encoder for %v could not be created", crex.Safe(reflect.TypeOf(v))).
			Err()
	}
	if err := d.Decode(v); err != nil {
		return nil, crex.From(err).
			Description("failed to convert a value of %v to a map", crex.Safe(reflect.TypeOf(v))).
			Err()
	}
	return m, nil
}

// Serializes a value to bytes in the given format.
//
// Delegates to [json.Marshal] or [yaml.Marshal] depending on the format.
// Returns [ErrUnsupportedFormat] for unknown formats.
func encodeValue(v any, f Format) ([]byte, error) {
	switch f {
	case JSON:
		return json.Marshal(v)
	case YAML:
		return yaml.Marshal(v)
	default:
		return nil, crex.Developerf(ErrUnsupportedFormat, "codec format %q is not one this package knows", crex.Safe(f))
	}
}
