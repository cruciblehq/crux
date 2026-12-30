package codec

import (
	"encoding"
	"encoding/base64"
	"encoding/json"
	"reflect"
	"strings"

	"github.com/cruciblehq/crux/crex"
	"github.com/go-viper/mapstructure/v2"
	"gopkg.in/yaml.v3"
)

// Messages of decoding failures, with %v for the type decoded into. A failed
// decode keeps the decoder's own text as its reason, since it names the key
// and the value at fault.
const (
	reasonCreateDecoder = "a decoder for %v could not be created"
	descDecodeValue     = "failed to decode the value into %v"
)

// Implemented by types that need custom decoding logic.
//
// When [Codec.FromMap] encounters a target type that implements this interface
// (at any depth in the struct tree), it delegates to Decode with the raw
// value instead of using the default field-by-field mapping. The raw value
// is typically a map[string]any but may be a string or other scalar when
// the source value is not a map.
type Decodable interface {

	// Decodes a raw value into the receiver.
	//
	// The given Codec carries the active tag namespace and should be used for
	// any nested [Codec.Field] or [Codec.FromMap] calls. The raw value is the
	// parsed representation from the source format, typically a map[string]any
	// but possibly a string or other scalar. Returning an error aborts the
	// outer [Codec.Decode], [Codec.FromMap], or [Codec.Field] call.
	Decode(c *Codec, raw any) error
}

// Populates dst from a map.
//
// Field names are matched by the codec's struct tag. Type coercions, such as
// a string into an int, are applied automatically. Fields with a `default:"X"`
// tag receive that default when absent from the input. At each node in the type
// tree, if the target implements [Decodable], its Decode method is called with
// the raw value.
func (c *Codec) FromMap(src map[string]any, dst any) error {
	d, err := mapstructure.NewDecoder(&mapstructure.DecoderConfig{
		TagName:          c.tag,
		Result:           dst,
		Squash:           true,
		WeaklyTypedInput: true,
		DecodeHook:       c.decoderHook(),
	})
	if err != nil {
		return crex.From(err).
			Reason(reasonCreateDecoder, crex.Safe(reflect.TypeOf(dst))).
			Err()
	}
	if err := d.Decode(src); err != nil {
		return crex.From(err).
			Description(descDecodeValue, crex.Safe(reflect.TypeOf(dst))).
			Err()
	}
	return c.applyMissingDefaults(reflect.ValueOf(dst), src)
}

// Populates v from data in the given format.
//
// The data is first parsed into a map, then applied to v via [Codec.FromMap].
// If v (or any nested field) implements [Decodable], its Decode method is
// called with the raw parsed value at that point in the tree. JSON carries
// []byte values as base64 strings, so JSON input decodes them back to bytes.
// YAML keeps positions, which fill the [Position] fields of structs.
func (c *Codec) Decode(data []byte, v any, f Format) error {
	m, positions, err := decodeMap(data, f)
	if err != nil {
		return err
	}
	copied := c.forFormat(f)
	copied.positions = positions
	return copied.FromMap(m, v)
}

// Returns a copy of c configured for values parsed from format f.
//
// The copy is also what [Decodable] implementations receive, so nested
// decoding follows the same rules.
func (c *Codec) forFormat(f Format) *Codec {
	copied := *c
	copied.base64Bytes = f == JSON
	return &copied
}

// Decodes a single struct field from a map.
//
// Looks up the key from the field's struct tag in src. If present, the raw
// value is decoded into the field with type coercion and hook dispatch. If
// absent, the default (if any) is applied. Returns a programming error if
// fieldName does not exist on v's type or v is not a pointer to a struct.
func (c *Codec) Field(src map[string]any, v any, fieldName string) error {
	field, sf, err := structField(v, fieldName)
	if err != nil {
		return err
	}
	key, _, _ := strings.Cut(sf.Tag.Get(c.tag), ",")
	rawVal, present := src[key]
	if !present {
		return c.applyFieldDefault(field, sf, src)
	}
	decoded, err := c.decodeAs(rawVal, sf.Type)
	if err != nil {
		return err
	}
	field.Set(decoded)

	nested, _ := rawVal.(map[string]any)
	return c.applyMissingDefaults(field, nested)
}

// Returns the field named name of the struct v points to, with its description.
//
// Fails with an error that blames the developer when v is not a pointer to a
// struct, or the struct has no such field.
func structField(v any, name string) (reflect.Value, reflect.StructField, error) {
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Pointer || rv.Elem().Kind() != reflect.Struct {
		return reflect.Value{}, reflect.StructField{}, crex.Fail(nil).
			Description("failed to decode field").
			Reason("the decode target is a %v where a pointer to a struct is expected", crex.Safe(reflect.TypeOf(v))).
			Blame(crex.BlameDeveloper).
			Err()
	}
	rv = rv.Elem()
	sf, ok := rv.Type().FieldByName(name)
	if !ok {
		return reflect.Value{}, reflect.StructField{}, crex.Fail(nil).
			Description("failed to decode field").
			Reason("%s has no field %q", crex.Safe(rv.Type().Name()), crex.Safe(name)).
			Blame(crex.BlameDeveloper).
			Err()
	}
	return rv.FieldByIndex(sf.Index), sf, nil
}

// Decodes raw into a new value of type t, with type coercion and c's hooks
// ([Codec.decoderHook]).
func (c *Codec) decodeAs(raw any, t reflect.Type) (reflect.Value, error) {
	tmp := reflect.New(t)
	d, err := mapstructure.NewDecoder(&mapstructure.DecoderConfig{
		TagName:          c.tag,
		Result:           tmp.Interface(),
		Squash:           true,
		WeaklyTypedInput: true,
		DecodeHook:       c.decoderHook(),
	})
	if err != nil {
		return reflect.Value{}, crex.From(err).
			Reason(reasonCreateDecoder, crex.Safe(t)).
			Err()
	}
	if err := d.Decode(raw); err != nil {
		return reflect.Value{}, crex.From(err).
			Description(descDecodeValue, crex.Safe(t)).
			Err()
	}
	return tmp.Elem(), nil
}

// Returns a decode hook that delegates to [Decodable.Decode] for any target
// type that implements [Decodable], and fills [Position] fields.
//
// A string bound for a type that implements [encoding.TextUnmarshaler], such
// as [netip.Addr], is decoded by it, since encoding writes such types as their
// text. When the codec decodes base64 bytes, a string bound for a []byte
// target is base64 decoded first.
func (c *Codec) decoderHook() mapstructure.DecodeHookFuncValue {
	iface := reflect.TypeFor[Decodable]()
	textIface := reflect.TypeFor[encoding.TextUnmarshaler]()
	bytesType := reflect.TypeFor[[]byte]()
	return func(from, to reflect.Value) (any, error) {
		data := from.Interface()
		if s, ok := data.(string); ok && c.base64Bytes && to.Type() == bytesType {
			b, err := base64.StdEncoding.DecodeString(s)
			if err != nil {
				return nil, crex.Wrap(ErrInvalidBase64, err)
			}
			return b, nil
		}
		if s, ok := data.(string); ok && reflect.PointerTo(to.Type()).Implements(textIface) {
			return decodeText(s, to.Type())
		}
		if !reflect.PointerTo(to.Type()).Implements(iface) {
			c.setPosition(to, from)
			return data, nil
		}
		result := reflect.New(to.Type())
		if err := result.Interface().(Decodable).Decode(c, data); err != nil {
			return nil, err
		}
		c.setPosition(result.Elem(), from)
		return result.Elem().Interface(), nil
	}
}

// Decodes the text s into a new value of type t, whose pointer implements
// [encoding.TextUnmarshaler].
func decodeText(s string, t reflect.Type) (any, error) {
	result := reflect.New(t)
	if err := result.Interface().(encoding.TextUnmarshaler).UnmarshalText([]byte(s)); err != nil {
		return nil, crex.From(err).
			Description(descDecodeValue, crex.Safe(t)).
			Err()
	}
	return result.Elem().Interface(), nil
}

// Deserializes bytes into a map from the given format, with each map's
// position when the format keeps them.
//
// Delegates to [json.Unmarshal] or [yaml.Unmarshal] depending on the format.
// Returns [ErrUnsupportedFormat] for unknown formats.
func decodeMap(data []byte, f Format) (map[string]any, map[uintptr]Position, error) {
	switch f {
	case JSON:
		var m map[string]any
		if err := json.Unmarshal(data, &m); err != nil {
			return nil, nil, crex.From(err).
				Description("failed to parse the data as JSON").
				Err()
		}
		return m, nil, nil
	case YAML:
		return decodeYAML(data)
	default:
		return nil, nil, crex.Developerf(ErrUnsupportedFormat, "codec format %q is not one this package knows", crex.Safe(f))
	}
}

// Deserializes YAML bytes into a map, with each map's position.
func decodeYAML(data []byte) (map[string]any, map[uintptr]Position, error) {
	var n yaml.Node
	if err := yaml.Unmarshal(data, &n); err != nil {
		return nil, nil, crex.From(err).
			Description("failed to parse the data as YAML").
			Err()
	}
	if len(n.Content) == 0 {
		return nil, nil, nil
	}
	var m map[string]any
	if err := n.Decode(&m); err != nil {
		return nil, nil, crex.From(err).
			Description("failed to decode the YAML document into a map").
			Err()
	}
	positions := make(map[uintptr]Position)
	collectPositions(&n, m, positions)
	return m, positions, nil
}
