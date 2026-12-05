package blueprint

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/cruciblehq/spec/manifest"
	"github.com/cruciblehq/spec/reference"
	"github.com/cruciblehq/spec/registry"
	"github.com/cruciblehq/utils-go/crex"
)

const (
	replicaSuffixLength = 4           // Length of the random suffix of a replica ID.
	localComputeHost    = "localhost" // Hostname of the single local compute in a blueprint plan.
	defaultComputeID    = "default"   // Identifier of the default compute created in a blueprint plan.
	mainWorker          = "main"      // Name of the one worker each replica has, until services declare workers.
)

// Builds a Crucible blueprint resource from its configuration.
type Builder struct {
	src      registry.Source   // Registry access for resolving service references.
	dir      string            // Base directory for services named by a relative directory.
	env      string            // Environment selector for the blueprint.
	resource manifest.Resource // Blueprint resource the plan is compiled from.
	compute  manifest.Compute  // Compute used as the plan's default.
}

// Returns a new Builder.
//
// src provides registry access for resolving service references. dir is the
// directory that services named by a relative directory are resolved against.
// env selects the blueprint environment to resolve. resource is the blueprint
// resource, which goes into the plan. compute is the plan's default compute.
// When its type is empty, it defaults to the local provider on localhost.
func NewBuilder(src registry.Source, dir, env string, resource manifest.Resource, compute manifest.Compute) *Builder {
	if compute.Type == "" {
		compute = defaultCompute()
	}
	return &Builder{
		src:      src,
		dir:      dir,
		env:      env,
		resource: resource,
		compute:  compute,
	}
}

// Builds the blueprint described by cfg and writes its plan to w.
//
// The plan references every service but does not include the service
// manifests or their runtime configs. The deployer pulls those separately
// when needed.
func (b *Builder) Build(ctx context.Context, cfg *manifest.Blueprint, w io.Writer) error {
	p, err := b.Plan(ctx, cfg)
	if err != nil {
		return err
	}
	return manifest.EncodePlan(w, p)
}

// Returns the plan of the blueprint described by cfg ([Builder.Build]).
func (b *Builder) Plan(ctx context.Context, cfg *manifest.Blueprint) (*manifest.Plan, error) {
	return resolvePlan(ctx, cfg, b.env, b.resource, b.src, b.dir, b.compute)
}

// Produces the plan for a blueprint without writing it to disk.
//
// The plan holds the blueprint resource, with its version in canonical form
// ([reference.Version.String]), since the plan's blueprint identity uses it.
// The selected environment is located by envID, then every service is resolved.
// Its manifest is pulled from src, or read from its directory resolved against
// dir. Its environment variables are validated. compute becomes the plan's
// default compute, and every service gets one replica in a slice of its own, on
// compute chosen by [binPack]. Network entries of the infrastructure are
// derived from the network specs of the containers. Returns the assembled
// plan, or an error from environment lookup or any service resolution.
func resolvePlan(ctx context.Context, cfg *manifest.Blueprint, envID string, resource manifest.Resource, src registry.Source, dir string, compute manifest.Compute) (*manifest.Plan, error) {
	env, err := findEnvironment(cfg, envID)
	if err != nil {
		return nil, err
	}

	v, err := reference.ParseVersion(resource.Version)
	if err != nil {
		return nil, crex.Wrap(ErrBuildPlan, err)
	}
	resource.Version = v.String()

	p := newPlan(cfg, resource, compute)
	results, err := resolveServices(ctx, cfg.Services, env, src, dir)
	if err != nil {
		return nil, err
	}
	for _, r := range results {
		p.Services = append(p.Services, r.service)
	}

	placement := binPack(results, p.Infrastructure.Compute)
	addSlices(p, env.ID, results, placement)

	p.Environments[env.ID] = *env
	deriveNetworks(p)
	return p, nil
}

// Produces a new plan for cfg, compiled from resource, with the default compute.
func newPlan(cfg *manifest.Blueprint, resource manifest.Resource, compute manifest.Compute) *manifest.Plan {
	return &manifest.Plan{
		Version:  manifest.PlanVersion,
		Resource: resource,
		Infrastructure: manifest.Infrastructure{
			Compute: map[string]manifest.Compute{
				defaultComputeID: compute,
			},
		},
		Environments: make(map[string]manifest.Environment),
		Slices:       make(map[string]manifest.Slice),
		Gateway:      cfg.Gateway,
	}
}

// Produces the default compute for a local blueprint plan.
func defaultCompute() manifest.Compute {
	return manifest.Compute{
		Type: manifest.ComputeTypeLocal,
		Config: &manifest.ComputeLocal{
			Host: localComputeHost,
		},
	}
}

// Resolves all services in a blueprint against the selected environment.
func resolveServices(ctx context.Context, services []manifest.Ref, env *manifest.Environment, src registry.Source, dir string) ([]serviceResult, error) {
	results := make([]serviceResult, 0, len(services))
	for _, service := range services {
		r, err := planService(ctx, service, env, src, dir)
		if err != nil {
			return nil, err
		}
		results = append(results, r)
	}
	return results, nil
}

// Gives every service one replica in a slice of its own, on the compute
// placement chose for it.
//
// The slices are numbered in the order of results. Each replica gets an ID
// ([replicaID]) and one worker with the service's container spec, and gets
// the selected environment.
func addSlices(p *manifest.Plan, envID string, results []serviceResult, placement map[string]string) {
	for i, r := range results {
		p.Slices[fmt.Sprintf("slice-%d", i+1)] = manifest.Slice{
			Compute: placement[r.service.ID],
			Replicas: []manifest.Replica{{
				ID:          replicaID(r.service.ID),
				Service:     r.service.ID,
				Environment: envID,
				Workers: []manifest.Worker{
					{Name: mainWorker, Spec: r.spec},
				},
			}},
		}
	}
}

// Returns a new ID for a replica of the service with ID service.
//
// The ID is the service ID and a random suffix, joined by a hyphen. The
// service ID is shortened when needed, so the ID fits
// [manifest.MaxReplicaIDLength].
func replicaID(service string) string {
	suffix := strings.ToLower(rand.Text()[:replicaSuffixLength])
	prefix := service[:min(len(service), manifest.MaxReplicaIDLength-replicaSuffixLength-1)]
	return fmt.Sprintf("%s-%s", strings.TrimRight(prefix, "-"), suffix)
}

// Resolved planning data for a single service.
type serviceResult struct {
	service manifest.Ref           // Service as the plan holds it, with its reference frozen.
	spec    manifest.ContainerSpec // Container spec of the service's worker.
}

// Resolves a single service reference into a serviceResult.
//
// Loads the service manifest, validates the environment variables, and checks
// that the service has an output stage.
func planService(ctx context.Context, service manifest.Ref, env *manifest.Environment, src registry.Source, dir string) (serviceResult, error) {
	source, serviceCfg, err := resolveService(ctx, service, src, dir)
	if err != nil {
		return serviceResult{}, err
	}

	if err := validateEnvironment(serviceCfg.Schema, env); err != nil {
		return serviceResult{}, err
	}

	if serviceCfg.OutputStage() == nil {
		return serviceResult{}, crex.Newf(ErrBuildPlan, "service %s has no output stage", service.ID)
	}

	return serviceResult{
		service: manifest.Ref{
			ID:   service.ID,
			Ref:  source,
			Args: service.Args,
		},
		spec: manifest.ContainerSpec{},
	}, nil
}

// Locates the selected environment in the blueprint.
//
// Returns an error if no environment with that ID is declared. When the
// blueprint declares no environments, returns an empty environment with that
// ID.
func findEnvironment(cfg *manifest.Blueprint, envID string) (*manifest.Environment, error) {
	for i := range cfg.Environments {
		if cfg.Environments[i].ID == envID {
			return &cfg.Environments[i], nil
		}
	}
	// When the blueprint declares no environments, no environment is required.
	if len(cfg.Environments) == 0 {
		return &manifest.Environment{ID: envID}, nil
	}
	return nil, crex.Newf(ErrBuildPlan, "environment %q not found", envID)
}

// Checks that the environment has a variable for every required service
// schema parameter ([manifest.Param.EnvName]).
//
// Parameters with a default value are skipped.
func validateEnvironment(schema *manifest.Schema, env *manifest.Environment) error {
	if schema == nil {
		return nil
	}
	for _, p := range schema.Params {
		if p.Default != nil {
			continue
		}
		if _, ok := env.Variables[p.EnvName()]; !ok {
			return crex.Newf(ErrBuildPlan, "environment %q has no variable %q for required param %q", env.ID, p.EnvName(), p.Name)
		}
	}
	return nil
}

// Places services on compute, returning the compute ID of each service.
//
// All services go to one compute, picked in map order, which is arbitrary
// when compute holds more than one. This is a placeholder. A real packer can
// replace it without changing callers.
func binPack(results []serviceResult, compute map[string]manifest.Compute) map[string]string {
	var computeID string
	for id := range compute {
		computeID = id
		break
	}
	placement := make(map[string]string, len(results))
	for _, r := range results {
		placement[r.service.ID] = computeID
	}
	return placement
}

// Loads a service's manifest config and returns it with the reference of the
// service in the plan.
//
// The service is pulled through src, from its registry or by copying the
// local package archive it names, resolved against dir when relative. Its
// reference in the plan is frozen to the digest of what was pulled, and to
// the version for a registry.
func resolveService(ctx context.Context, service manifest.Ref, src registry.Source, dir string) (string, *manifest.Service, error) {
	ref, err := src.Parse(string(manifest.TypeService), service.Ref)
	if err != nil {
		return "", nil, errService(service.ID, err)
	}
	result, err := src.Pull(ctx, ref.Resolve(dir))
	if err != nil {
		return "", nil, errService(service.ID, err)
	}
	cfg, err := readService(service.ID, result.Extracted)
	if err != nil {
		return "", nil, err
	}
	return result.Reference, cfg, nil
}

// Decodes the service manifest held in dir for the service with the given id.
func readService(id, dir string) (*manifest.Service, error) {
	f, err := os.Open(filepath.Join(dir, manifest.ManifestFile))
	if err != nil {
		return nil, errServiceAt(id, dir, err)
	}
	defer f.Close()
	m, err := manifest.Decode(f)
	if err != nil {
		return nil, errServiceAt(id, dir, err)
	}
	cfg, err := manifest.As[*manifest.Service](m)
	if err != nil {
		return nil, errServiceAt(id, dir, err)
	}
	return cfg, nil
}
