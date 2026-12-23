package blueprint

import (
	"context"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/reference"
	"github.com/cruciblehq/crux/registry"
)

// Registry resources read while a plan is built, by reference.
type resourceSet map[string]*registry.Resource

// Reads the registry resource ref names through src, once for each reference.
func (s resourceSet) read(ctx context.Context, src registry.Source, ref *reference.Reference) (*registry.Resource, error) {
	key := ref.String()
	if r, ok := s[key]; ok {
		return r, nil
	}
	r, err := src.ReadResource(ctx, ref)
	if err != nil {
		return nil, crex.Wrapf(ErrBuildPlan, err, "resource %s", ref)
	}
	s[key] = r
	return r, nil
}
