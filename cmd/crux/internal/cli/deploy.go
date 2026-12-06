package cli

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/cruciblehq/crux/compute"
	"github.com/cruciblehq/crux/resource"
	"github.com/cruciblehq/crux/resource/blueprint"
	"github.com/cruciblehq/spec/agent"
	"github.com/cruciblehq/spec/manifest"
	"github.com/cruciblehq/spec/reference"
	"github.com/cruciblehq/spec/registry"
	"github.com/cruciblehq/utils-go/crex"
)

// Environment a service deployed on its own gets.
const serviceEnvironment = "default"

// Description of errors from the deploy command.
const descDeploy = "cannot deploy"

// Represents the 'crux deploy' command.
type DeployCmd struct {
	Provider string `arg:"" help:"Provider to deploy to, such as 'local'."`
	Registry string `help:"Registry to resolve service references with (default: the one set with 'crux registry use')."`
}

// Deploys the project in the directory set by -C through the provider.
//
// A blueprint is deployed from the plan 'crux build' compiled. A service is
// deployed on its own from the package 'crux build' made, wrapped in a
// blueprint named after the service, at the service version. Nothing is built
// here. Every version of the blueprint already on the instance is stopped and
// removed first, then the packages of local resources are imported, and the
// blueprint is created and started.
func (c *DeployCmd) Run(ctx context.Context) error {
	return crex.From(blameUserForRefusal(c.deploy(ctx))).
		Description(descDeploy).
		Err()
}

// Performs the deployment for [DeployCmd.Run], which describes any error it
// returns.
func (c *DeployCmd) deploy(ctx context.Context) error {
	man, err := readProjectManifest()
	if err != nil {
		return err
	}
	src, err := openRegistrySource(c.Registry)
	if err != nil {
		return err
	}
	p, err := c.plan(ctx, src, man)
	if err != nil {
		return err
	}
	if err := admitServices(src, p.Services); err != nil {
		return err
	}
	computeID, instance, err := c.target(p)
	if err != nil {
		return err
	}

	provider, err := compute.ProviderFor(compute.ProviderName(c.Provider))
	if err != nil {
		return err
	}
	a, err := provider.ConnectInstance(ctx, instance)
	if err != nil {
		return localError(err, descDeploy, "Run 'crux local start' to start the local environment first.")
	}
	defer a.Close()

	id, info := agent.BlueprintInfoFor(p, computeID)
	slog.Info("deploying...",
		"blueprint", id,
		"provider", c.Provider,
	)
	if err := deployTo(ctx, a, id, info); err != nil {
		return err
	}
	slog.Info("deployed", "blueprint", id)
	return nil
}

// Deploys the blueprint id with info on the instance of a.
//
// Every version of the blueprint already on the instance is stopped and
// removed first, then the packages of local resources are imported, and
// the blueprint is created and started.
func deployTo(ctx context.Context, a agent.Agent, id manifest.BlueprintID, info agent.BlueprintInfo) error {
	if _, err := removeBlueprints(ctx, a, id.Name); err != nil {
		return err
	}
	if err := importLocalResources(ctx, a, info.Services); err != nil {
		return err
	}
	if err := a.CreateBlueprint(ctx, id, info); err != nil {
		return err
	}
	return a.StartBlueprint(ctx, id)
}

// Returns the plan to deploy for the project whose manifest is man.
func (c *DeployCmd) plan(ctx context.Context, src registry.Source, man *manifest.Manifest) (*manifest.Plan, error) {
	switch man.Resource.Type {
	case manifest.TypeBlueprint:
		return builtPlan()
	case manifest.TypeService:
		return c.servicePlan(ctx, src, man)
	default:
		return nil, crex.Fail(nil).
			Reason("a %s cannot be deployed", man.Resource.Type).
			Recovery("Deploy a blueprint or a service.").
			Blame(crex.BlameUser).
			Err()
	}
}

// Reads the plan 'crux build' compiled for the blueprint project.
//
// The plan must name its blueprint and version, since the instance tags
// everything it runs with them.
func builtPlan() (*manifest.Plan, error) {
	path := filepath.Join(resource.BuildDir(RootCmd.Context), manifest.PlanFile)
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, crex.From(err).
			Reason("the blueprint has not been built").
			Recovery("Run 'crux build' first.").
			Blame(crex.BlameUser).
			Err()
	}
	if err != nil {
		return nil, crex.From(crex.Explain(err)).
			Reason("the plan at %s could not be read", path).
			Err()
	}
	defer f.Close()
	p, err := manifest.DecodePlan(f)
	if err != nil {
		return nil, crex.From(err).
			Reason("the plan at %s is not valid", path).
			Recovery("Run 'crux build' again.").
			Err()
	}
	if err := p.BlueprintID().Validate(); err != nil {
		return nil, crex.From(err).
			Reason("the plan at %s does not name a valid blueprint version", path).
			Recovery("Run 'crux build' again.").
			Err()
	}
	return p, nil
}

// Compiles the plan of a service deployed on its own.
//
// The service becomes the only service of a blueprint named after it,
// from the package 'crux build' made, at the service version.
func (c *DeployCmd) servicePlan(ctx context.Context, src registry.Source, man *manifest.Manifest) (*manifest.Plan, error) {
	pkg := resource.PackagePath(RootCmd.Context)
	if _, err := os.Stat(pkg); errors.Is(err, fs.ErrNotExist) {
		return nil, crex.From(err).
			Reason("the service has not been built").
			Recovery("Run 'crux build' first.").
			Blame(crex.BlameUser).
			Err()
	} else if err != nil {
		return nil, crex.From(crex.Explain(err)).
			Reason("the package at %s could not be read", pkg).
			Err()
	}
	id, err := reference.NewLocalIdentifier(string(manifest.TypeService), pkg)
	if err != nil {
		return nil, err
	}
	ref, err := reference.New(id, "", nil)
	if err != nil {
		return nil, err
	}

	cfg := &manifest.Blueprint{
		Services: []manifest.Ref{
			{ID: resourceID(man.Resource.Name), Ref: ref.String()},
		},
	}
	res := manifest.Resource{
		Type:        manifest.TypeBlueprint,
		Name:        man.Resource.Name,
		Description: man.Resource.Description,
		Version:     man.Resource.Version,
	}
	p, err := blueprint.NewBuilder(src, RootCmd.Context, serviceEnvironment, res, manifest.Compute{}).Plan(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if err := p.BlueprintID().Validate(); err != nil {
		return nil, crex.From(err).
			Reason("service %q at version %q cannot be deployed as a blueprint", man.Resource.Name, man.Resource.Version).
			Recovery("Write resource.name in crucible.yaml as namespace/name.").
			Blame(crex.BlameUser).
			Err()
	}
	return p, nil
}

// Returns the compute of plan p that the provider runs, and the instance that
// runs it.
//
// Only the local provider can be deployed to for now. Its one instance runs
// the one local compute of the plan.
func (c *DeployCmd) target(p *manifest.Plan) (string, string, error) {
	if err := checkProvider(c.Provider); err != nil {
		return "", "", err
	}
	var found []string
	for id, cp := range p.Infrastructure.Compute {
		if cp.Type == manifest.ComputeTypeLocal {
			found = append(found, id)
		}
	}
	if len(found) != 1 {
		return "", "", crex.Fail(nil).
			Reason("the plan has %d local compute where exactly one is expected", crex.Safe(len(found))).
			Recovery("Build the blueprint for a single local compute.").
			Blame(crex.BlameUser).
			Err()
	}
	return found[0], compute.DefaultLocalInstanceID(), nil
}

// Returns an error unless blueprints can be deployed through the provider
// named name. Only the local provider can for now.
func checkProvider(name string) error {
	if compute.ProviderName(name) != compute.Local {
		return crex.Fail(nil).
			Reason("provider %q cannot be deployed to", name).
			Recovery("Use the %q provider.", compute.Local).
			Blame(crex.BlameUser).
			Err()
	}
	return nil
}

// Stops and removes every version of the blueprint named name on the instance,
// and returns how many versions it removed.
func removeBlueprints(ctx context.Context, a agent.Agent, name string) (int, error) {
	blueprints, err := a.ListBlueprints(ctx)
	if err != nil {
		return 0, err
	}
	removed := 0
	for _, b := range blueprints {
		if b.Name != name {
			continue
		}
		state, err := a.ReadBlueprint(ctx, b)
		if err != nil {
			return removed, err
		}
		if state.Started {
			slog.Info("stopping blueprint...", "blueprint", b)
			if err := a.StopBlueprint(ctx, b); err != nil {
				return removed, err
			}
		}
		slog.Info("removing blueprint...", "blueprint", b)
		if err := a.RemoveBlueprint(ctx, b); err != nil {
			return removed, err
		}
		removed++
	}
	return removed, nil
}

// Imports the package of every local resource among services into the agent.
func importLocalResources(ctx context.Context, a agent.Agent, services []manifest.Ref) error {
	for _, s := range services {
		ref, err := reference.Parse(s.Ref, string(manifest.TypeService))
		if err != nil {
			return err
		}
		if !ref.IsLocal() {
			continue
		}
		if err := importPackage(ctx, a, ref.LocalPath()); err != nil {
			return crex.AtName(err, "service", s.ID)
		}
	}
	return nil
}

// Imports the package archive at path into the agent.
//
// The agent checks the archive against the digest the blueprint names when the
// blueprint is created.
func importPackage(ctx context.Context, a agent.Agent, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return crex.From(crex.Explain(err)).
			Reason("the package at %s could not be read", path).
			Err()
	}
	defer f.Close()
	_, err = a.ImportPackage(ctx, f)
	return err
}

// Returns an error when src refuses a service of a plan ([registry.Source.Admit]).
func admitServices(src registry.Source, services []manifest.Ref) error {
	for _, s := range services {
		ref, err := reference.Parse(s.Ref, string(manifest.TypeService))
		if err != nil {
			return err
		}
		if err := src.Admit(ref); err != nil {
			return crex.From(err).
				Reason("service %q is a local resource, which is refused", s.ID).
				Recovery("Use a registry reference, or run without --no-local-resources.").
				Blame(crex.BlameUser).
				Err()
		}
	}
	return nil
}

// Returns the last component of the path of a resource name (e.g., "my-api"
// from "myns/my-api").
func resourceID(name string) string {
	if i := strings.LastIndex(name, "/"); i >= 0 {
		return name[i+1:]
	}
	return name
}
