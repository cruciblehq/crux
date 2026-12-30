package blueprint

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cruciblehq/crux/archive"
	"github.com/cruciblehq/crux/manifest"
	"github.com/cruciblehq/crux/manifest/bundle"
	"github.com/cruciblehq/crux/reference"
	"github.com/cruciblehq/crux/registry"
)

const serviceManifest = `version: 0
resource:
  type: service
  name: ns/api
  version: 1.0.0
entrypoint: ["/bin/api"]
stages:
  - name: service
    from: ns/base 1.0.0
    steps:
      - run: "true"
`

func testResource() manifest.Resource {
	return manifest.Resource{
		Type:    manifest.TypeBlueprint,
		Name:    "ns/shop",
		Version: "1.0.0",
	}
}

func writeServiceManifest(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, manifest.ManifestFile), []byte(serviceManifest), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Writes the bundle of the files in src to path and returns its frozen local
// reference.
func writeBundle(t *testing.T, src, path string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := archive.Write(f, src, "", archive.Zstd); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	digest, err := reference.ComputeDigest(f)
	if err != nil {
		t.Fatal(err)
	}
	id, err := reference.NewLocalIdentifier(string(manifest.TypeService), path)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := reference.New(id, nil, digest)
	if err != nil {
		t.Fatal(err)
	}
	return ref.String()
}

// Points at a registry that does not exist, so any registry call fails.
func unreachableSource(t *testing.T) registry.Source {
	t.Helper()
	src, err := registry.NewSource(reference.MustParseRegistry("http://127.0.0.1:1"), "ns", t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	return src
}

func testBuilder(t *testing.T, dir string, res manifest.Resource) *Builder {
	t.Helper()
	b, err := NewBuilder(unreachableSource(t), dir, "dev", res, bundle.Compute{})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestBuilderPlanLocalService(t *testing.T) {
	src := t.TempDir()
	writeServiceManifest(t, src)
	path := filepath.Join(t.TempDir(), "api.tar.zst")
	frozen := writeBundle(t, src, path)
	cfg := &manifest.Blueprint{
		Services: []manifest.ServiceRef{
			{Ref: manifest.Ref{ID: "api", Ref: fmt.Sprintf("file://%s", path), Args: manifest.Args{"size": "small"}}},
		},
	}

	p, err := testBuilder(t, "/elsewhere", testResource()).Plan(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	if len(p.Services) != 1 || p.Services[0].ID != "api" || p.Services[0].Ref != frozen {
		t.Errorf("Services = %+v, want api at %q", p.Services, frozen)
	}
	if p.Services[0].Args["size"] != "small" {
		t.Errorf("Services[0].Args = %v, want size=small", p.Services[0].Args)
	}
	if p.Blueprint != testResource() {
		t.Errorf("Blueprint = %+v, want %+v", p.Blueprint, testResource())
	}
	s, ok := p.Slices["slice-1"]
	if !ok || len(s.Replicas) != 1 || s.Replicas[0].Service != "api" {
		t.Fatalf("Slices = %+v, want slice-1 with one replica of api", p.Slices)
	}
	if s.Compute != defaultComputeID {
		t.Errorf("slice of api is on compute %q, want %q", s.Compute, defaultComputeID)
	}
	if err := p.Validate(); err != nil {
		t.Errorf("plan is not valid: %v", err)
	}
}

func TestBuilderPlanRelativeLocalService(t *testing.T) {
	src := t.TempDir()
	writeServiceManifest(t, src)
	base := t.TempDir()
	frozen := writeBundle(t, src, filepath.Join(base, "services", "api.tar.zst"))
	cfg := &manifest.Blueprint{
		Services: []manifest.ServiceRef{
			{Ref: manifest.Ref{ID: "api", Ref: "file:services/api.tar.zst"}},
		},
	}

	p, err := testBuilder(t, base, testResource()).Plan(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	if len(p.Services) != 1 || p.Services[0].Ref != frozen {
		t.Errorf("Services = %+v, want api at %q", p.Services, frozen)
	}
}

func TestBuilderPlanLocalServiceWithoutManifest(t *testing.T) {
	path := filepath.Join(t.TempDir(), "api.tar.zst")
	writeBundle(t, t.TempDir(), path)
	cfg := &manifest.Blueprint{
		Services: []manifest.ServiceRef{
			{Ref: manifest.Ref{ID: "api", Ref: fmt.Sprintf("file://%s", path)}},
		},
	}

	_, err := testBuilder(t, "/elsewhere", testResource()).Plan(context.Background(), cfg)
	if !errors.Is(err, ErrBuildPlan) {
		t.Fatalf("Plan = %v, want ErrBuildPlan", err)
	}
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Plan = %v, want os.ErrNotExist", err)
	}
}

func TestBuilderPlanCanonicalVersion(t *testing.T) {
	res := testResource()
	res.Version = "v1.0.0+build.7"

	p, err := testBuilder(t, "/elsewhere", res).Plan(context.Background(), &manifest.Blueprint{})
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	if p.Blueprint.Version != "1.0.0" {
		t.Errorf("Blueprint.Version = %q, want %q", p.Blueprint.Version, "1.0.0")
	}
}

func TestNewBuilderInvalidVersion(t *testing.T) {
	res := testResource()
	res.Version = "1.0"

	if _, err := NewBuilder(unreachableSource(t), "/elsewhere", "dev", res, bundle.Compute{}); !errors.Is(err, ErrInvalidBuilder) {
		t.Errorf("NewBuilder() = %v, want %v", err, ErrInvalidBuilder)
	}
}

func TestNewBuilderNotBlueprint(t *testing.T) {
	res := testResource()
	res.Type = manifest.TypeService

	if _, err := NewBuilder(unreachableSource(t), "/elsewhere", "dev", res, bundle.Compute{}); !errors.Is(err, ErrInvalidBuilder) {
		t.Errorf("NewBuilder() = %v, want %v", err, ErrInvalidBuilder)
	}
}

func TestNewBuilder(t *testing.T) {
	src := unreachableSource(t)

	b, err := NewBuilder(src, "/work", "prod", testResource(), bundle.Compute{})
	if err != nil {
		t.Fatalf("NewBuilder() = %v, want nil", err)
	}
	if b.src.Registry() != src.Registry() {
		t.Errorf("src registry = %q, want %q", b.src.Registry(), src.Registry())
	}
	if b.dir != "/work" {
		t.Errorf("dir = %q, want /work", b.dir)
	}
	if b.env != "prod" {
		t.Errorf("env = %q, want prod", b.env)
	}
	if b.resource != testResource() {
		t.Errorf("resource = %+v, want %+v", b.resource, testResource())
	}
	if b.compute.Type != bundle.ComputeTypeLocal {
		t.Errorf("compute.Type = %q, want %q", b.compute.Type, bundle.ComputeTypeLocal)
	}
	localCfg, ok := b.compute.Config.(*bundle.ComputeLocal)
	if !ok {
		t.Fatalf("compute.Config = %T, want *bundle.ComputeLocal", b.compute.Config)
	}
	if localCfg.Host != localComputeHost {
		t.Errorf("compute host = %q, want %q", localCfg.Host, localComputeHost)
	}

	custom, err := NewBuilder(src, "/work", "prod", testResource(), bundle.Compute{
		Type: bundle.ComputeTypeLocal,
		Config: &bundle.ComputeLocal{
			Host: "example.com",
		},
	})
	if err != nil {
		t.Fatalf("NewBuilder() = %v, want nil", err)
	}
	customCfg, ok := custom.compute.Config.(*bundle.ComputeLocal)
	if !ok {
		t.Fatalf("custom compute.Config = %T, want *bundle.ComputeLocal", custom.compute.Config)
	}
	if customCfg.Host != "example.com" {
		t.Errorf("custom host = %q, want example.com", customCfg.Host)
	}
}

func TestFindEnv(t *testing.T) {
	cfg := &manifest.Blueprint{
		Envs: []manifest.Env{
			{ID: "dev"},
			{ID: "prod"},
		},
	}

	env, err := findEnv(cfg, "prod")
	if err != nil {
		t.Fatalf("findEnv prod: %v", err)
	}
	if env.ID != "prod" {
		t.Fatalf("env.ID = %q, want prod", env.ID)
	}

	if _, err := findEnv(cfg, "missing"); !errors.Is(err, ErrBuildPlan) {
		t.Fatalf("findEnv missing = %v, want ErrBuildPlan", err)
	}

	// A blueprint with no environments yields a synthetic empty one.
	empty := &manifest.Blueprint{}
	env, err = findEnv(empty, "any")
	if err != nil {
		t.Fatalf("findEnv with no environments: %v", err)
	}
	if env.ID != "any" {
		t.Fatalf("synthetic env.ID = %q, want any", env.ID)
	}
}

func TestValidateEnv(t *testing.T) {
	// A nil schema requires nothing.
	if err := validateEnv(nil, &manifest.Env{}); err != nil {
		t.Fatalf("nil schema: %v", err)
	}

	schema := &manifest.Schema{
		Params: []manifest.Param{
			{Name: "required"},
			{Name: "optional", Default: "x"},
		},
	}

	// Missing required variable fails.
	if err := validateEnv(schema, &manifest.Env{}); !errors.Is(err, ErrBuildPlan) {
		t.Fatalf("missing required = %v, want ErrBuildPlan", err)
	}

	// Required variable present, optional omitted: valid.
	env := &manifest.Env{
		Vars: map[string]string{
			"REQUIRED": "v",
		},
	}
	if err := validateEnv(schema, env); err != nil {
		t.Fatalf("required present: %v", err)
	}
}

func TestAddAllSlices(t *testing.T) {
	services := []service{
		{desc: bundle.Service{ID: "a"}},
		{desc: bundle.Service{ID: "b"}},
	}
	p := &bundle.Plan{Slices: make(map[string]bundle.Slice)}

	addAllSlices(p, "prod", services, "only")
	if len(p.Slices) != 2 {
		t.Fatalf("slices = %d, want 2, one for each service", len(p.Slices))
	}
	for id, s := range p.Slices {
		if s.Compute != "only" {
			t.Errorf("slice %s compute = %q, want \"only\"", id, s.Compute)
		}
		if w := s.Replicas[0].Workers[0]; w.Profile != bundle.ProfileWorker {
			t.Errorf("slice %s worker profile = %q, want %q", id, w.Profile, bundle.ProfileWorker)
		}
	}
}

func TestReplicaID(t *testing.T) {
	id := replicaID("api")
	if len(id) != len("api-")+replicaSuffixLength || id[:4] != "api-" {
		t.Errorf("replicaID(api) = %q, want api- and a suffix of %d characters", id, replicaSuffixLength)
	}
	r := bundle.Replica{
		ID:      id,
		Service: "api",
		Workers: []bundle.Worker{
			{Name: "main"},
		},
	}
	if err := r.Validate(); err != nil {
		t.Errorf("Replica{ID: %q}.Validate() = %v, want nil", id, err)
	}
}

func TestReplicaID_LongService(t *testing.T) {
	serviceID := fmt.Sprintf("a%s", strings.Repeat("-b", 31))
	id := replicaID(serviceID)
	r := bundle.Replica{
		ID:      id,
		Service: serviceID,
		Workers: []bundle.Worker{
			{Name: "main"},
		},
	}
	if err := r.Validate(); err != nil {
		t.Errorf("Replica{ID: %q}.Validate() = %v, want nil", id, err)
	}
}
