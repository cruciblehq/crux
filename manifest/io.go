package manifest

import (
	"io"

	"github.com/cruciblehq/crux/codec"
	"github.com/cruciblehq/crux/crex"
)

// Returns the manifest configuration as T.
//
// Returns [ErrInvalidManifest] when the configuration is not a T.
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
// Returns [ErrInvalidManifest] when the data is not a manifest.
func Decode(r io.Reader) (*Manifest, error) {
	var m Manifest
	if err := decode(r, &m, ErrInvalidManifest); err != nil {
		return nil, err
	}
	return &m, nil
}

// Encodes m as YAML to w.
//
// Returns [ErrInvalidManifest] when m cannot be encoded.
func Encode(w io.Writer, m *Manifest) error {
	return encode(w, m, ErrInvalidManifest)
}

// Reads all of r and decodes it as YAML into v.
//
// A decoding failure is wrapped with sentinel, the sentinel of what v is.
func decode(r io.Reader, v any, sentinel error) error {
	data, err := io.ReadAll(r)
	if err != nil {
		return crex.From(crex.Explain(err)).
			Reason("the YAML document could not be read").
			Err()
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
	if _, err := w.Write(data); err != nil {
		return crex.From(crex.Explain(err)).
			Reason("the YAML document could not be written").
			Err()
	}
	return nil
}
