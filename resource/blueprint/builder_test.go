package blueprint

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cruciblehq/spec/manifest"
	"github.com/cruciblehq/spec/reference"
	"github.com/cruciblehq/spec/registry"
	"github.com/cruciblehq/utils-go/archive"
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

// Writes the package archive of the files in src to path and returns its
// frozen local reference.
func writePackage(t *testing.T, src, path string) string {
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
	ref, err := reference.New(id, "", digest)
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

func TestResolvePlanLocalService(t *testing.T) {
	src := t.TempDir()
	writeServiceManifest(t, src)
	path := filepath.Join(t.TempDir(), "api.tar.zst")
	frozen := writePackage(t, src, path)
	cfg := &manifest.Blueprint{
		Services: []manifest.Ref{
			{ID: "api", Ref: fmt.Sprintf("file://%s", path), Args: manifest.Args{"size": "small"}},
		},
	}

	p, err := resolvePlan(context.Background(), cfg, "dev", testResource(), unreachableSource(t), "/elsewhere", defaultCompute())
	if err != nil {
		t.Fatalf("resolvePlan: %v", err)
	}
	if len(p.Services) != 1 || p.Services[0].ID != "api" || p.Services[0].Ref != frozen {
		t.Errorf("Services = %+v, want api at %q", p.Services, frozen)
	}
	if p.Services[0].Args["size"] != "small" {
		t.Errorf("Services[0].Args = %v, want size=small", p.Services[0].Args)
	}
	if p.Resource != testResource() {
		t.Errorf("Resource = %+v, want %+v", p.Resource, testResource())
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

func TestResolvePlanRelativeLocalService(t *testing.T) {
	src := t.TempDir()
	writeServiceManifest(t, src)
	base := t.TempDir()
	frozen := writePackage(t, src, filepath.Join(base, "services", "api.tar.zst"))
	cfg := &manifest.Blueprint{
		Services: []manifest.Ref{
			{ID: "api", Ref: "file:services/api.tar.zst"},
		},
	}

	p, err := resolvePlan(context.Background(), cfg, "dev", testResource(), unreachableSource(t), base, defaultCompute())
	if err != nil {
		t.Fatalf("resolvePlan: %v", err)
	}
	if len(p.Services) != 1 || p.Services[0].Ref != frozen {
		t.Errorf("Services = %+v, want api at %q", p.Services, frozen)
	}
}

func TestResolvePlanLocalServiceWithoutManifest(t *testing.T) {
	path := filepath.Join(t.TempDir(), "api.tar.zst")
	writePackage(t, t.TempDir(), path)
	cfg := &manifest.Blueprint{
		Services: []manifest.Ref{
			{ID: "api", Ref: fmt.Sprintf("file://%s", path)},
		},
	}

	_, err := resolvePlan(context.Background(), cfg, "dev", testResource(), unreachableSource(t), "/elsewhere", defaultCompute())
	if !errors.Is(err, ErrBuildPlan) {
		t.Fatalf("resolvePlan = %v, want ErrBuildPlan", err)
	}
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("resolvePlan = %v, want os.ErrNotExist", err)
	}
}

func TestResolvePlanCanonicalVersion(t *testing.T) {
	res := testResource()
	res.Version = "v1.0.0+build.7"

	p, err := resolvePlan(context.Background(), &manifest.Blueprint{}, "dev", res, unreachableSource(t), "/elsewhere", defaultCompute())
	if err != nil {
		t.Fatalf("resolvePlan: %v", err)
	}
	if p.Resource.Version != "1.0.0" {
		t.Errorf("Resource.Version = %q, want %q", p.Resource.Version, "1.0.0")
	}
}

func TestResolvePlanInvalidVersion(t *testing.T) {
	res := testResource()
	res.Version = "1.0"

	_, err := resolvePlan(context.Background(), &manifest.Blueprint{}, "dev", res, unreachableSource(t), "/elsewhere", defaultCompute())
	if !errors.Is(err, ErrBuildPlan) {
		t.Errorf("resolvePlan = %v, want ErrBuildPlan", err)
	}
}

func TestNewBuilder(t *testing.T) {
	src, err := registry.NewSource(reference.MustParseRegistry("http://reg"), "ns", "/cache", nil)
	if err != nil {
		t.Fatal(err)
	}

	b := NewBuilder(src, "/work", "prod", testResource(), manifest.Compute{})
	if b == nil {
		t.Fatal("NewBuilder returned nil")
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
	if b.compute.Type != manifest.ComputeTypeLocal {
		t.Errorf("compute.Type = %q, want %q", b.compute.Type, manifest.ComputeTypeLocal)
	}
	localCfg, ok := b.compute.Config.(*manifest.ComputeLocal)
	if !ok {
		t.Fatalf("compute.Config = %T, want *manifest.ComputeLocal", b.compute.Config)
	}
	if localCfg.Host != localComputeHost {
		t.Errorf("compute host = %q, want %q", localCfg.Host, localComputeHost)
	}

	custom := NewBuilder(src, "/work", "prod", testResource(), manifest.Compute{
		Type: manifest.ComputeTypeLocal,
		Config: &manifest.ComputeLocal{
			Host: "example.com",
		},
	})
	customCfg, ok := custom.compute.Config.(*manifest.ComputeLocal)
	if !ok {
		t.Fatalf("custom compute.Config = %T, want *manifest.ComputeLocal", custom.compute.Config)
	}
	if customCfg.Host != "example.com" {
		t.Errorf("custom host = %q, want example.com", customCfg.Host)
	}
}

func TestFindEnvironment(t *testing.T) {
	cfg := &manifest.Blueprint{
		Environments: []manifest.Environment{
			{ID: "dev"},
			{ID: "prod"},
		},
	}

	env, err := findEnvironment(cfg, "prod")
	if err != nil {
		t.Fatalf("findEnvironment prod: %v", err)
	}
	if env.ID != "prod" {
		t.Fatalf("env.ID = %q, want prod", env.ID)
	}

	if _, err := findEnvironment(cfg, "missing"); !errors.Is(err, ErrBuildPlan) {
		t.Fatalf("findEnvironment missing = %v, want ErrBuildPlan", err)
	}

	// A blueprint with no environments yields a synthetic empty one.
	empty := &manifest.Blueprint{}
	env, err = findEnvironment(empty, "any")
	if err != nil {
		t.Fatalf("findEnvironment no-envs: %v", err)
	}
	if env.ID != "any" {
		t.Fatalf("synthetic env.ID = %q, want any", env.ID)
	}
}

func TestValidateEnvironment(t *testing.T) {
	// A nil schema requires nothing.
	if err := validateEnvironment(nil, &manifest.Environment{}); err != nil {
		t.Fatalf("nil schema: %v", err)
	}

	schema := &manifest.Schema{
		Params: []manifest.Param{
			{Name: "required"},
			{Name: "optional", Default: "x"},
		},
	}

	// Missing required variable fails.
	if err := validateEnvironment(schema, &manifest.Environment{}); !errors.Is(err, ErrBuildPlan) {
		t.Fatalf("missing required = %v, want ErrBuildPlan", err)
	}

	// Required variable present, optional omitted: valid.
	env := &manifest.Environment{
		Variables: map[string]string{
			"REQUIRED": "v",
		},
	}
	if err := validateEnvironment(schema, env); err != nil {
		t.Fatalf("required present: %v", err)
	}
}

func TestBinPack(t *testing.T) {
	results := []serviceResult{
		{service: manifest.Ref{ID: "a"}},
		{service: manifest.Ref{ID: "b"}},
	}
	compute := map[string]manifest.Compute{
		"only": {},
	}

	got := binPack(results, compute)
	if got["a"] != "only" || got["b"] != "only" {
		t.Fatalf("binPack = %v, want both on \"only\"", got)
	}

	// With no compute, services map to no compute.
	empty := binPack(results, map[string]manifest.Compute{})
	if empty["a"] != "" || empty["b"] != "" {
		t.Fatalf("binPack without compute = %v, want no compute", empty)
	}
}

func TestReplicaID(t *testing.T) {
	id := replicaID("api")
	if len(id) != len("api-")+replicaSuffixLength || id[:4] != "api-" {
		t.Errorf("replicaID(api) = %q, want api- and a suffix of %d characters", id, replicaSuffixLength)
	}
	r := manifest.Replica{
		ID:      id,
		Service: "api",
		Workers: []manifest.Worker{
			{Name: "main"},
		},
	}
	if err := r.Validate(); err != nil {
		t.Errorf("Replica{ID: %q}.Validate() = %v, want nil", id, err)
	}
}

func TestReplicaID_LongService(t *testing.T) {
	service := fmt.Sprintf("a%s", strings.Repeat("-b", 31))
	id := replicaID(service)
	r := manifest.Replica{
		ID:      id,
		Service: service,
		Workers: []manifest.Worker{
			{Name: "main"},
		},
	}
	if err := r.Validate(); err != nil {
		t.Errorf("Replica{ID: %q}.Validate() = %v, want nil", id, err)
	}
}
