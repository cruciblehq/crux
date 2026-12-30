package codec

import (
	"reflect"
	"strconv"
	"strings"

	"github.com/cruciblehq/crux/crex"
)

// Struct tag key used to declare a field default.
const defaultTag = "default"

// Reason of a failure to parse a field's default, with %q for the default's
// text and %v for the field's type.
const reasonParseDefault = "default %q is not a valid %v"

// Applies the defaults declared in struct tags to unset fields in a struct.
//
// Walks v recursively through fields that are structs or pointers to structs.
// A default is applied only when the field's key is absent from the source map
// src. Fields that were explicitly provided in the input (even as zero) are
// never overwritten.
func (c *Codec) applyMissingDefaults(v reflect.Value, src map[string]any) error {
	v = deref(v)
	if v.Kind() != reflect.Struct {
		return nil
	}
	t := v.Type()
	for i := 0; i < t.NumField(); i++ {
		if err := c.applyFieldDefault(v.Field(i), t.Field(i), src); err != nil {
			return err
		}
	}
	return nil
}

// Applies the default for a single struct field.
//
// If the field is a struct or a non-nil pointer to a struct, it recurses via
// [Codec.applyMissingDefaults] with a nested map. Otherwise the default is
// applied only when the field's key is absent from src. Values provided
// explicitly are never overwritten.
func (c *Codec) applyFieldDefault(field reflect.Value, sf reflect.StructField, src map[string]any) error {
	rawTag := sf.Tag.Get(c.tag)
	name, _, _ := strings.Cut(rawTag, ",")

	if shouldRecurseInto(field) {
		return c.applyMissingDefaults(field, nestedSource(src, name))
	}

	if src != nil {
		if _, present := src[name]; present {
			return nil
		}
	}

	def, ok := sf.Tag.Lookup(defaultTag)
	if !ok {
		return nil
	}
	if err := setDefault(field, def); err != nil {
		return crex.From(err).
			Description("failed to set default value").
			Reason("the default of field %s is not valid", crex.Safe(sf.Name)).
			Blame(crex.BlameDeveloper).
			Err()
	}
	return nil
}

// Returns the nested source map for a struct field.
//
// For squashed fields (empty name) the parent map is returned so that key
// lookups stay at the same level. For named fields the corresponding nested
// map is extracted. Returns nil when the key is absent or not a map.
func nestedSource(src map[string]any, name string) map[string]any {
	if src == nil {
		return nil
	}
	if name == "" {
		return src
	}
	m, _ := src[name].(map[string]any)
	return m
}

// Whether a field should be recursed into for defaults.
//
// Returns true for struct values and for non-nil pointers to structs. All
// other kinds return false.
func shouldRecurseInto(field reflect.Value) bool {
	switch field.Kind() {
	case reflect.Struct:
		return true
	case reflect.Pointer:
		return !field.IsNil() && field.Type().Elem().Kind() == reflect.Struct
	}
	return false
}

// Dereferences a pointer Value to its element.
//
// Returns the element for non-nil pointers, the zero [reflect.Value]
// for nil pointers, and the value unchanged for other kinds.
func deref(v reflect.Value) reflect.Value {
	if v.Kind() == reflect.Ptr {
		if v.IsNil() {
			return reflect.Value{}
		}
		return v.Elem()
	}
	return v
}

// Assigns a string default to a scalar reflect.Value.
//
// Parses val into the field's kind using the appropriate strconv
// function. Supports string, bool, all int/uint widths, and
// float32/float64. Returns an error for unsupported kinds or if
// the string cannot be parsed.
func setDefault(field reflect.Value, val string) error {
	switch field.Kind() {
	case reflect.String:
		field.SetString(val)
	case reflect.Bool:
		b, err := strconv.ParseBool(val)
		if err != nil {
			return crex.From(err).
				Reason(reasonParseDefault, val, crex.Safe(field.Kind())).
				Err()
		}
		field.SetBool(b)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, err := strconv.ParseInt(val, 0, field.Type().Bits())
		if err != nil {
			return crex.From(err).
				Reason(reasonParseDefault, val, crex.Safe(field.Kind())).
				Err()
		}
		field.SetInt(n)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		n, err := strconv.ParseUint(val, 0, field.Type().Bits())
		if err != nil {
			return crex.From(err).
				Reason(reasonParseDefault, val, crex.Safe(field.Kind())).
				Err()
		}
		field.SetUint(n)
	case reflect.Float32, reflect.Float64:
		n, err := strconv.ParseFloat(val, field.Type().Bits())
		if err != nil {
			return crex.From(err).
				Reason(reasonParseDefault, val, crex.Safe(field.Kind())).
				Err()
		}
		field.SetFloat(n)
	default:
		return crex.Fail(nil).
			Description("failed to set default value").
			Reason("field type %s cannot have a default", crex.Safe(field.Type().String())).
			Blame(crex.BlameDeveloper).
			Err()
	}
	return nil
}
