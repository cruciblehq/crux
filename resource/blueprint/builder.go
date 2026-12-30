package blueprint

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest"
	"github.com/cruciblehq/crux/manifest/bundle"
	"github.com/cruciblehq/crux/reference"
	"github.com/cruciblehq/crux/registry"
)

const (
	replicaSuffixLength = 4           // Length of a replica ID's random suffix.
	localComputeHost    = "localhost" // The single local compute's hostname in a blueprint plan.
	defaultComputeID    = "default"   // Identifier of the default compute created in a blueprint plan.
	mainWorker          = "main"      // Name of the one worker each replica has, until services declare workers.
)

// Builds a Crucible blueprint resource from its configuration.
type Builder struct {
	src      registry.Source   // Registry access for resolving service references.
	dir      string            // Base directory for services named by a relative directory.
	env      string            // Environment selector for the blueprint.
	resource manifest.Resource // Blueprint resource the plan is compiled from.
	compute  bundle.Compute    // Compute used as the plan's default.
}

// Returns a new Builder.
//
// src provides registry access for resolving service references. dir is the
// directory that services named by a relative directory are resolved against.
// env selects the blueprint environment to resolve. resource is the blueprint
// resource, which goes into the plan. compute is the plan's default compute.
// When its type is empty, it defaults to the local provider on localhost. Fails
// with [ErrInvalidBuilder] when resource is not a valid blueprint resource.
func NewBuilder(src registry.Source, dir, env string, resource manifest.Resource, compute bundle.Compute) (*Builder, error) {
	if compute.Type == "" {
		compute = defaultCompute()
	}
	b := &Builder{
		src:      src,
		dir:      dir,
		env:      env,
		resource: resource,
		compute:  compute,
	}
	if err := b.Validate(); err != nil {
		return nil, err
	}
	return b, nil
}

// Builds the blueprint described by cfg and writes its plan to w.
//
// The plan references every service but does not include the service manifests
// or their runtime configurations. The deployer pulls those separately.
func (b *Builder) Build(ctx context.Context, cfg *manifest.Blueprint, w io.Writer) error {
	p, err := b.Plan(ctx, cfg)
	if err != nil {
		return err
	}
	return bundle.EncodePlan(w, p)
}

// Returns the blueprint's plan described by cfg ([Builder.Build]).
//
// cfg is validated. The plan holds the blueprint resource, with its version
// in canonical form ([reference.Version.String]). Every service is resolved
// ([Builder.resolveService]) and every dependency bound ([binder.bindAll]).
// The builder's compute becomes the plan's only compute, and every service
// gets one replica in a slice of its own on it. The plan is validated before
// it is returned. Fails with [ErrBuildPlan].
func (b *Builder) Plan(ctx context.Context, cfg *manifest.Blueprint) (*bundle.Plan, error) {
	if err := cfg.Validate(); err != nil {
		return nil, crex.Wrap(ErrBuildPlan, err)
	}
	blueprint, err := b.blueprint()
	if err != nil {
		return nil, err
	}
	env, err := findEnv(cfg, b.env)
	if err != nil {
		return nil, err
	}
	interfaces := make(interfaceSet)
	services, err := b.resolveAllServices(ctx, cfg.Services, env, interfaces)
	if err != nil {
		return nil, err
	}
	bindings, err := newBinder(b.src, services, interfaces).bindAll(ctx, cfg.Services)
	if err != nil {
		return nil, err
	}
	p := &bundle.Plan{
		Version:   bundle.PlanVersion,
		Blueprint: blueprint,
		Infrastructure: bundle.Infrastructure{
			Compute: map[string]bundle.Compute{
				defaultComputeID: b.compute,
			},
		},
		Envs: map[string]manifest.Env{
			env.ID: *env,
		},
		Slices:  make(map[string]bundle.Slice),
		Gateway: cfg.Gateway,
	}
	addAllServices(p, services, bindings)
	addAllSlices(p, env.ID, services, defaultComputeID)
	if err := p.Validate(); err != nil {
		return nil, crex.Wrap(ErrBuildPlan, err)
	}
	return p, nil
}

// Validates the builder.
//
// The resource must be a valid blueprint resource. Fails with [ErrInvalidBuilder].
func (b *Builder) Validate() error {
	if err := b.resource.Validate(); err != nil {
		return crex.Wrap(ErrInvalidBuilder, err)
	}
	if b.resource.Type != manifest.TypeBlueprint {
		return crex.Newf(ErrInvalidBuilder, "resource %q is a %s where a %s is expected", b.resource.Name, b.resource.Type, manifest.TypeBlueprint)
	}
	return nil
}

// Returns the builder's resource with its version in canonical form.
func (b *Builder) blueprint() (manifest.Resource, error) {
	v, err := reference.ParseVersion(b.resource.Version)
	if err != nil {
		return manifest.Resource{}, crex.Wrap(ErrBuildPlan, err)
	}
	res := b.resource
	res.Version = v.String()
	return res, nil
}

// Produces the default compute for a local blueprint plan.
func defaultCompute() bundle.Compute {
	return bundle.Compute{
		Type: bundle.ComputeTypeLocal,
		Config: &bundle.ComputeLocal{
			Host: localComputeHost,
		},
	}
}

// Loads each service the blueprint refers to in refs, checks it against env,
// and pulls the interfaces it implements into interfaces.
func (b *Builder) resolveAllServices(ctx context.Context, refs []manifest.ServiceRef, env *manifest.Env, interfaces interfaceSet) ([]service, error) {
	services := make([]service, 0, len(refs))
	for _, ref := range refs {
		s, err := b.resolveService(ctx, ref, env, interfaces)
		if err != nil {
			return nil, err
		}
		services = append(services, s)
	}
	return services, nil
}

// Adds each of services to p, with its bindings from bindings, by service ID.
func addAllServices(p *bundle.Plan, services []service, bindings map[string]map[string]bundle.Binding) {
	for _, s := range services {
		desc := s.desc
		desc.Bindings = bindings[desc.ID]
		p.Services = append(p.Services, desc)
	}
}

// Gives each of services one replica in a slice of its own, on the compute
// with ID computeID.
//
// The slices are numbered in the order of services. Each replica gets an ID
// ([replicaID]) and one worker with the worker profile, and gets the selected
// environment.
func addAllSlices(p *bundle.Plan, envID string, services []service, computeID string) {
	for i, s := range services {
		p.Slices[fmt.Sprintf("slice-%d", i+1)] = bundle.Slice{
			Compute: computeID,
			Replicas: []bundle.Replica{{
				ID:      replicaID(s.desc.ID),
				Service: s.desc.ID,
				Env:     envID,
				Workers: []bundle.Worker{
					{
						Name:    mainWorker,
						Profile: bundle.ProfileWorker,
					},
				},
			}},
		}
	}
}

// Returns a new ID for a replica of the service with ID serviceID.
//
// The ID is the service ID and a random suffix, joined by a hyphen. The service
// ID is shortened when needed, so the ID fits [bundle.MaxReplicaIDLength].
func replicaID(serviceID string) string {
	suffix := strings.ToLower(rand.Text()[:replicaSuffixLength])
	prefix := serviceID[:min(len(serviceID), bundle.MaxReplicaIDLength-replicaSuffixLength-1)]
	return fmt.Sprintf("%s-%s", strings.TrimRight(prefix, "-"), suffix)
}

// Loads the service the blueprint refers to in ref.
//
// Loads the service manifest ([Builder.loadService]), validates the variables
// of env, checks that the service has an output stage, and combines its ingress
// with that of the interfaces it implements, which it pulls into interfaces.
func (b *Builder) resolveService(ctx context.Context, ref manifest.ServiceRef, env *manifest.Env, interfaces interfaceSet) (service, error) {
	s, err := b.loadService(ctx, ref)
	if err != nil {
		return service{}, err
	}

	if err := validateEnv(s.cfg.Schema, env); err != nil {
		return service{}, err
	}

	if s.cfg.Stages.OutputStage() == nil {
		return service{}, crex.Newf(ErrBuildPlan, "service %s has no output stage", ref.ID)
	}

	ingress, err := interfaces.serviceIngress(ctx, b.src, ref.ID, s.cfg)
	if err != nil {
		return service{}, err
	}

	s.desc.Ingress = ingress
	return s, nil
}

// Locates the selected environment in the blueprint.
//
// When the blueprint declares no environments, returns an empty environment
// with that ID. Returns an error if no environment with that ID is declared.
func findEnv(cfg *manifest.Blueprint, envID string) (*manifest.Env, error) {
	for i := range cfg.Envs {
		if cfg.Envs[i].ID == envID {
			return &cfg.Envs[i], nil
		}
	}
	// When the blueprint declares no environments, no environment is required.
	if len(cfg.Envs) == 0 {
		return &manifest.Env{ID: envID}, nil
	}
	return nil, crex.Newf(ErrBuildPlan, "environment %q not found", envID)
}

// Checks that the environment has a variable for every required service schema
// parameter ([manifest.Param.VarName]).
//
// Parameters with a default value are skipped.
func validateEnv(schema *manifest.Schema, env *manifest.Env) error {
	if schema == nil {
		return nil
	}
	for _, p := range schema.Params {
		if p.Default != nil {
			continue
		}
		if _, ok := env.Vars[p.VarName()]; !ok {
			return crex.Newf(ErrBuildPlan, "environment %q has no variable %q for required parameter %q", env.ID, p.VarName(), p.Name)
		}
	}
	return nil
}

// Loads a service's manifest and returns the service as the plan holds it,
// without its ingress, with the manifest's resource and configuration.
//
// The service is pulled through the builder's source, from its registry or by
// copying the local bundle it names, resolved against the builder's directory
// when relative. Its reference in the plan is frozen to the digest of what was
// pulled, and to the version for a registry.
func (b *Builder) loadService(ctx context.Context, ref manifest.ServiceRef) (service, error) {
	parsed, err := b.src.Parse(string(manifest.TypeService), ref.Ref.Ref)
	if err != nil {
		return service{}, errService(ref.ID, err)
	}
	result, err := b.src.Pull(ctx, parsed.Resolve(b.dir))
	if err != nil {
		return service{}, errService(ref.ID, err)
	}
	m, err := readManifest(result.Extracted)
	if err != nil {
		return service{}, errServiceAt(ref.ID, result.Extracted, err)
	}
	cfg, err := manifest.As[*manifest.Service](m)
	if err != nil {
		return service{}, errServiceAt(ref.ID, result.Extracted, err)
	}
	return service{
		desc: bundle.Service{
			ID:   ref.ID,
			Ref:  result.Reference,
			Args: ref.Args,
		},
		resource: m.Resource,
		cfg:      cfg,
	}, nil
}

// Decodes the manifest held in dir and returns its configuration, which must
// be a T.
func readConfig[T any](dir string) (T, error) {
	m, err := readManifest(dir)
	if err != nil {
		var zero T
		return zero, err
	}
	return manifest.As[T](m)
}

// Decodes the manifest held in dir.
func readManifest(dir string) (*manifest.Manifest, error) {
	f, err := os.Open(filepath.Join(dir, manifest.ManifestFile))
	if err != nil {
		return nil, crex.Wrapf(ErrBuildPlan, crex.Explain(err), "file %s could not be opened", filepath.Join(dir, manifest.ManifestFile))
	}
	defer f.Close()
	return manifest.Decode(f)
}
