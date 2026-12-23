package blueprint

import (
	"context"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest"
	"github.com/cruciblehq/crux/registry"
)

// Description of a failure to pull an interface, with its reference.
const descInterface = "interface %s"

// Interfaces pulled while a plan is built, by interface reference.
type interfaceSet map[string]*manifest.Interface

// Pulls the interface ref names through src, once for each reference.
func (s interfaceSet) pull(ctx context.Context, src registry.Source, ref string) (*manifest.Interface, error) {
	if i, ok := s[ref]; ok {
		return i, nil
	}
	parsed, err := src.Parse(string(manifest.TypeInterface), ref)
	if err != nil {
		return nil, crex.Wrapf(ErrBuildPlan, err, descInterface, ref)
	}
	result, err := src.Pull(ctx, parsed)
	if err != nil {
		return nil, crex.Wrapf(ErrBuildPlan, err, descInterface, ref)
	}
	i, err := readConfig[*manifest.Interface](result.Extracted)
	if err != nil {
		return nil, crex.Wrapf(ErrBuildPlan, err, descInterface, ref)
	}
	s[ref] = i
	return i, nil
}

// Returns the ingress of the service with ID id: its own ports, and those of
// every interface cfg implements, which it pulls into s through src.
func (s interfaceSet) serviceIngress(ctx context.Context, src registry.Source, id string, cfg *manifest.Service) (manifest.Ingress, error) {
	implemented := make(map[string]manifest.Ingress, len(cfg.Implements))
	for _, ref := range cfg.Implements {
		i, err := s.pull(ctx, src, ref)
		if err != nil {
			return nil, errService(id, err)
		}
		implemented[ref] = i.Ingress
	}
	ingress, err := cfg.Ingress.Combine(implemented)
	if err != nil {
		return nil, errService(id, err)
	}
	return ingress, nil
}
