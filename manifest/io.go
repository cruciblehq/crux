package manifest

import (
	"io"

	"github.com/cruciblehq/crux/utils/codec"
	"github.com/cruciblehq/crux/utils/crex"
)

// Returns the manifest config as T.
//
// Returns [ErrInvalidManifest] when the config is not a T.
func As[T any](m *Manifest) (T, error) {
	cfg, ok := m.Config.(T)
	if !ok {
		var zero T
		return zero, crex.Newf(ErrInvalidManifest, "manifest configuration has type %T where %T is expected", m.Config, *new(T))
	}
	return cfg, nil
}

// Decodes a YAML manifest from r.
//
// Returns [ErrInvalidManifest] when the data is not a manifest. Errors from r
// are returned as they are.
func Decode(r io.Reader) (*Manifest, error) {
	var m Manifest
	if err := decode(r, &m, ErrInvalidManifest); err != nil {
		return nil, err
	}
	return &m, nil
}

// Encodes m as YAML to w.
//
// Returns [ErrInvalidManifest] when m cannot be encoded. Errors from w are
// returned as they are.
func Encode(w io.Writer, m *Manifest) error {
	return encode(w, m, ErrInvalidManifest)
}

// Decodes a YAML plan from r.
//
// Returns [ErrInvalidPlan] when the data is not a plan. Errors from r are
// returned as they are.
func DecodePlan(r io.Reader) (*Plan, error) {
	var p Plan
	if err := decode(r, &p, ErrInvalidPlan); err != nil {
		return nil, err
	}
	return &p, nil
}

// Encodes p as YAML to w.
//
// Returns [ErrInvalidPlan] when p cannot be encoded. Errors from w are
// returned as they are.
func EncodePlan(w io.Writer, p *Plan) error {
	return encode(w, p, ErrInvalidPlan)
}

// Reads all of r and decodes it as YAML into v.
//
// A decoding failure is wrapped with sentinel, the sentinel of what v is.
func decode(r io.Reader, v any, sentinel error) error {
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	if err := codec.Decode(data, v, codec.YAML); err != nil {
		return crex.Wrap(sentinel, err)
	}
	return nil
}

// Encodes v as YAML and writes it to w.
//
// An encoding failure is wrapped with sentinel, the sentinel of what v is.
func encode(w io.Writer, v any, sentinel error) error {
	data, err := codec.Encode(v, codec.YAML)
	if err != nil {
		return crex.Wrap(sentinel, err)
	}
	_, err = w.Write(data)
	return err
}
