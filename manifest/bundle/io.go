package bundle

import (
	"io"

	"github.com/cruciblehq/crux/codec"
	"github.com/cruciblehq/crux/crex"
)

// Decodes a YAML plan from r.
//
// Returns [ErrInvalidPlan] when the data is not a plan.
func DecodePlan(r io.Reader) (*Plan, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, crex.From(crex.Explain(err)).
			Reason("the plan could not be read").
			Err()
	}
	var p Plan
	if err := codec.Decode(data, &p, codec.YAML); err != nil {
		return nil, crex.Wrap(ErrInvalidPlan, err)
	}
	return &p, nil
}

// Validates p and encodes it as YAML to w.
//
// Returns [ErrInvalidPlan] when p is not valid or cannot be encoded.
func EncodePlan(w io.Writer, p *Plan) error {
	if err := p.Validate(); err != nil {
		return err
	}
	data, err := codec.Encode(p, codec.YAML)
	if err != nil {
		return crex.Wrap(ErrInvalidPlan, err)
	}
	if _, err := w.Write(data); err != nil {
		return crex.From(crex.Explain(err)).
			Reason("the plan could not be written").
			Err()
	}
	return nil
}
