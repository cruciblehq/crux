package resource

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/manifest"
	"github.com/cruciblehq/crux/registry"
)

func TestBuildInvalidManifest(t *testing.T) {
	var src registry.Source
	m := manifest.Manifest{
		Resource: manifest.Resource{
			Type: manifest.ResourceType("bogus"),
		},
	}
	if _, err := Build(context.Background(), m, src, nil, "", "", ""); !errors.Is(err, manifest.ErrInvalidManifest) {
		t.Fatalf("Build(bogus) = %v, want %v", err, manifest.ErrInvalidManifest)
	}
}

func TestBuildWidgetUnsupported(t *testing.T) {
	var src registry.Source
	m := manifest.Manifest{
		Resource: manifest.Resource{
			Type:    manifest.TypeWidget,
			Name:    "crucible/widget",
			Version: "1.0.0",
		},
		Config: &manifest.Widget{
			Main: "index.js",
		},
	}
	if _, err := Build(context.Background(), m, src, nil, "", "", t.TempDir()); !errors.Is(err, ErrUnsupportedType) {
		t.Fatalf("Build(widget) = %v, want %v", err, ErrUnsupportedType)
	}
}

func TestBuildRuntimeAgentUnavailable(t *testing.T) {
	var src registry.Source
	m := manifest.Manifest{
		Resource: manifest.Resource{
			Type:    manifest.TypeRuntime,
			Name:    "crucible/runtime",
			Version: "1.0.0",
		},
		Config: &manifest.Runtime{
			Stages: manifest.Recipe{{}},
		},
	}
	dial := func(context.Context) (agent.Agent, error) {
		return nil, agent.ErrUnavailable
	}

	if _, err := Build(context.Background(), m, src, dial, "", "", t.TempDir()); !errors.Is(err, agent.ErrUnavailable) {
		t.Fatalf("Build(runtime) = %v, want %v", err, agent.ErrUnavailable)
	}
}

func machineManifest() manifest.Manifest {
	return manifest.Manifest{
		Resource: manifest.Resource{
			Type:    manifest.TypeMachine,
			Name:    "crucible/machine",
			Version: "1.0.0",
		},
		Config: &manifest.Machine{
			Agent: "4a57508c0e1f2d3b4a5c6d7e8f9a0b1c2d3e4f50",
		},
	}
}

func stageMachine(t *testing.T, output string) {
	t.Helper()
	for _, arch := range manifest.MachineArchs() {
		if err := os.WriteFile(filepath.Join(output, manifest.MachineDiskFile(arch)), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestBuildMachine(t *testing.T) {
	var src registry.Source
	output := t.TempDir()
	stageMachine(t, output)

	if _, err := Build(context.Background(), machineManifest(), src, nil, "", "", output); err != nil {
		t.Fatalf("Build(machine) = %v, want nil", err)
	}
}

func TestBuildMachineMissingDisk(t *testing.T) {
	var src registry.Source
	output := t.TempDir()
	stageMachine(t, output)
	if err := os.Remove(filepath.Join(output, manifest.MachineDiskFile(manifest.MachineArchARM64))); err != nil {
		t.Fatal(err)
	}

	_, err := Build(context.Background(), machineManifest(), src, nil, "", "", output)

	if !errors.Is(err, ErrBuildOutputNotFound) {
		t.Fatalf("Build(machine) = %v, want %v", err, ErrBuildOutputNotFound)
	}
}

func TestBuildInterface(t *testing.T) {
	var src registry.Source
	output := t.TempDir()
	m := manifest.Manifest{
		Resource: manifest.Resource{
			Type:    manifest.TypeInterface,
			Name:    "crucible/postgres-interface",
			Version: "1.0.0",
		},
		Config: &manifest.Interface{},
	}
	if _, err := Build(context.Background(), m, src, nil, "", "", output); err != nil {
		t.Fatalf("Build(interface) = %v, want nil", err)
	}
	got, err := ReadManifest(output)
	if err != nil {
		t.Fatalf("ReadManifest() = %v, want nil", err)
	}
	if got.Resource != m.Resource {
		t.Errorf("Resource = %+v, want %+v", got.Resource, m.Resource)
	}
}

func TestBuildMachineMissingFile(t *testing.T) {
	var src registry.Source
	if _, err := Build(context.Background(), machineManifest(), src, nil, "", "", t.TempDir()); !errors.Is(err, ErrBuildOutputNotFound) {
		t.Fatalf("Build(machine) = %v, want ErrBuildOutputNotFound", err)
	}
}
