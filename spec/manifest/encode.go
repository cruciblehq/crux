package manifest

import (
	"maps"

	"github.com/cruciblehq/crux/utils/codec"
	"github.com/cruciblehq/crux/utils/crex"
)

// Converts v to a map[string]any.
//
// If v implements [codec.Encodable], its Encode method is called and the
// result is asserted as a map[string]any. Otherwise [codec.Codec.ToMap] is
// used. Returns [ErrInvalidConfig] if v cannot be encoded or the encoded value
// is not a map.
func encodeToMap(c *codec.Codec, v any) (map[string]any, error) {
	if enc, ok := v.(codec.Encodable); ok {
		raw, err := enc.Encode(c)
		if err != nil {
			return nil, crex.Wrap(ErrInvalidConfig, err)
		}
		m, ok := raw.(map[string]any)
		if !ok {
			return nil, crex.Newf(ErrInvalidConfig, "encoded configuration %T is not a map", raw)
		}
		return m, nil
	}
	m, err := c.ToMap(v)
	if err != nil {
		return nil, crex.Wrap(ErrInvalidConfig, err)
	}
	return m, nil
}

// Merges src into dst, returning an error if any key appears in both.
//
// On success dst is modified in place and returned. The merge is safe to use
// for combining two disjoint encoded maps (for example, a manifest envelope
// and a config block) where key collisions indicate a structural problem.
func mergeMap(dst, src map[string]any) (map[string]any, error) {
	for k := range dst {
		if _, exists := src[k]; exists {
			return nil, crex.Newf(ErrInvalidConfig, "configuration field %q has the name of a manifest field", k)
		}
	}
	maps.Copy(dst, src)
	return dst, nil
}
