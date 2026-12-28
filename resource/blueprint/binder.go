package blueprint

import (
	"context"
	"maps"
	"slices"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest"
	"github.com/cruciblehq/crux/manifest/bundle"
	"github.com/cruciblehq/crux/reference"
	"github.com/cruciblehq/crux/registry"
)

// Binds the dependencies of a plan's services.
//
// A dependency on an interface is weakly bound to any service that implements
// a version of the interface. A dependency on a service is strongly bound to
// that service at a version the dependency accepts. The registry determines
// which of the two a dependency names.
type binder struct {
	src        registry.Source          // Registry access for reading the resources dependencies name.
	services   map[string]serviceResult // Planned services, by ID.
	interfaces interfaceSet             // Interfaces the planned services implement.
	resources  resourceSet              // Registry resources the dependencies name.
}

// Returns a binder for the services of results, which implement the interfaces
// in interfaces, reading resources through src.
func newBinder(src registry.Source, results []serviceResult, interfaces interfaceSet) *binder {
	services := make(map[string]serviceResult, len(results))
	for _, r := range results {
		services[r.service.ID] = r
	}
	return &binder{
		src:        src,
		services:   services,
		interfaces: interfaces,
		resources:  make(resourceSet),
	}
}

// Returns the binding of every dependency of every service in services, by
// service ID and dependency name ([binder.bindAllDependencies]).
func (b *binder) bindAll(ctx context.Context, services []manifest.ServiceRef) (map[string]map[string]bundle.Binding, error) {
	all := make(map[string]map[string]bundle.Binding)
	for _, s := range services {
		bindings, err := b.bindAllDependencies(ctx, s)
		if err != nil {
			return nil, err
		}
		if len(bindings) > 0 {
			all[s.ID] = bindings
		}
	}
	return all, nil
}

// Returns the binding of every dependency s declares, by dependency name.
//
// Every dependency must be bound, and every binding must name a dependency s
// declares. Fails with [ErrBuildPlan].
func (b *binder) bindAllDependencies(ctx context.Context, s manifest.ServiceRef) (map[string]bundle.Binding, error) {
	cfg := b.services[s.ID].cfg
	if err := checkAllBindingsDeclared(s, cfg); err != nil {
		return nil, err
	}
	bindings := make(map[string]bundle.Binding, len(cfg.Requires))
	for _, name := range slices.Sorted(maps.Keys(cfg.Requires)) {
		binding, err := b.bind(ctx, s, name, cfg.Requires[name])
		if err != nil {
			return nil, err
		}
		bindings[name] = binding
	}
	return bindings, nil
}

// Fails with [ErrBuildPlan] when s binds a dependency its manifest cfg does
// not declare.
func checkAllBindingsDeclared(s manifest.ServiceRef, cfg *manifest.Service) error {
	for _, name := range slices.Sorted(maps.Keys(s.Bindings)) {
		if _, ok := cfg.Requires[name]; !ok {
			return crex.Newf(ErrBuildPlan, "service %q binds dependency %q, which it does not declare", s.ID, name)
		}
	}
	return nil
}

// Returns the service's binding for the dependency name, which requires req.
//
// The type of the resource req names is read from the registry. Fails with
// [ErrBuildPlan] when the dependency is not bound, is bound to a service that
// is not planned, names a resource that is neither an interface nor a
// service, or the bound service does not fill it ([binder.bindInterface],
// [bindService]).
func (b *binder) bind(ctx context.Context, s manifest.ServiceRef, name string, req manifest.Requirement) (bundle.Binding, error) {
	target, err := b.boundService(s, name)
	if err != nil {
		return bundle.Binding{}, err
	}
	// The interface type only lets the reference parse; the registry gives the resource's type.
	ref, err := b.src.Parse(string(manifest.TypeInterface), req.Ref)
	if err != nil {
		return bundle.Binding{}, errService(s.ID, err)
	}
	res, err := b.resources.read(ctx, b.src, ref)
	if err != nil {
		return bundle.Binding{}, errService(s.ID, err)
	}
	switch res.Type {
	case string(manifest.TypeInterface):
		return b.bindInterface(s, name, req, target)
	case string(manifest.TypeService):
		return bindService(s, name, ref, target)
	default:
		return bundle.Binding{}, crex.Newf(ErrBuildPlan, "dependency %q of service %q names a %s, which is neither an interface nor a service", name, s.ID, res.Type)
	}
}

// Returns the planned service that the service's dependency name is bound to.
//
// Fails with [ErrBuildPlan] when the dependency is not bound, or is bound to
// a service that is not planned.
func (b *binder) boundService(s manifest.ServiceRef, name string) (serviceResult, error) {
	binding, ok := s.Bindings[name]
	if !ok {
		return serviceResult{}, crex.Newf(ErrBuildPlan, "dependency %q of service %q is not bound", name, s.ID)
	}
	target, ok := b.services[binding.Service]
	if !ok {
		return serviceResult{}, crex.Newf(ErrBuildPlan, "dependency %q of service %q is bound to service %q, which the blueprint does not have", name, s.ID, binding.Service)
	}
	return target, nil
}

// Returns the service's binding of the dependency name to target, for a
// dependency on the interface req names.
//
// The binding gives the dependent the ports of the interface target implements.
// Fails with [ErrBuildPlan] when target implements no version of the interface
// req accepts.
func (b *binder) bindInterface(s manifest.ServiceRef, name string, req manifest.Requirement, target serviceResult) (bundle.Binding, error) {
	id := target.service.ID
	impl, err := implementation(req.Ref, target.cfg.Implements)
	if err != nil {
		return bundle.Binding{}, errService(id, err)
	}
	if impl == "" {
		return bundle.Binding{}, crex.Newf(ErrBuildPlan, "service %q, bound to dependency %q of service %q, does not implement %s", id, name, s.ID, req.Ref)
	}
	return bundle.Binding{
		Service: id,
		Ports:   slices.Sorted(maps.Keys(b.interfaces[impl].Ingress)),
	}, nil
}

// Returns the service's binding of the dependency name to target, for a
// dependency on the service ref names.
//
// The binding gives the dependent all of target's ports. Fails with
// [ErrBuildPlan] when target is another resource than the one ref
// names, or has a version ref does not accept.
func bindService(s manifest.ServiceRef, name string, ref *reference.Reference, target serviceResult) (bundle.Binding, error) {
	id := target.service.ID
	if target.resource.Name != ref.Identifier.Path() {
		return bundle.Binding{}, crex.Newf(ErrBuildPlan, "service %q, bound to dependency %q of service %q, is %s where %s is required", id, name, s.ID, target.resource.Name, ref.Identifier.Path())
	}
	if err := checkVersion(s, name, ref, target); err != nil {
		return bundle.Binding{}, err
	}
	return bundle.Binding{
		Service: id,
		Ports:   slices.Sorted(maps.Keys(target.service.Ingress)),
	}, nil
}

// Fails with [ErrBuildPlan] when target, bound to the service's dependency
// name, has a version ref does not accept.
func checkVersion(s manifest.ServiceRef, name string, ref *reference.Reference, target serviceResult) error {
	id := target.service.ID
	v, err := reference.ParseVersion(target.resource.Version)
	if err != nil {
		return errService(id, err)
	}
	ok, err := ref.Version().MatchesVersion(v)
	if err != nil {
		return errService(id, err)
	}
	if !ok {
		return crex.Newf(ErrBuildPlan, "service %q, bound to dependency %q of service %q, has version %s, which %s does not accept", id, name, s.ID, v, ref.Version())
	}
	return nil
}

// Returns the interface reference in implements that satisfies requirement,
// or "" when none does.
func implementation(requirement string, implements []string) (string, error) {
	for _, impl := range implements {
		ok, err := manifest.InterfaceReferenceMatches(requirement, impl)
		if err != nil {
			return "", err
		}
		if ok {
			return impl, nil
		}
	}
	return "", nil
}
