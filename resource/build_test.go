package resource

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/cruciblehq/spec/manifest"
	"github.com/cruciblehq/spec/registry"
)

func TestBuildUnsupportedType(t *testing.T) {
	var src registry.Source
	m := manifest.Manifest{Resource: manifest.Resource{Type: manifest.ResourceType("bogus")}}
	if _, err := Build(context.Background(), m, src, "", "", ""); !errors.Is(err, ErrUnsupportedType) {
		t.Fatalf("Build(bogus) = %v, want ErrUnsupportedType", err)
	}
}

func machineManifest() manifest.Manifest {
	return manifest.Manifest{
		Version:  1,
		Resource: manifest.Resource{Type: manifest.TypeMachine, Name: "crucible/machine", Version: "1.0.0"},
		Config:   &manifest.Machine{},
	}
}

func TestBuildMachine(t *testing.T) {
	var src registry.Source
	output := t.TempDir()
	for _, arch := range manifest.MachineArchs() {
		for _, name := range []string{manifest.MachineDiskFile(arch), manifest.MachineAgentFile(arch)} {
			if err := os.WriteFile(filepath.Join(output, name), nil, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}

	result, err := Build(context.Background(), machineManifest(), src, "", "", output)
	if err != nil {
		t.Fatalf("Build(machine) = %v, want nil", err)
	}
	if result.Output != output {
		t.Errorf("Output = %q, want %q", result.Output, output)
	}
	if _, err := os.Stat(filepath.Join(output, manifest.ManifestFile)); err != nil {
		t.Errorf("manifest not written: %v", err)
	}
	if err := Verify(output, manifest.TypeMachine); err != nil {
		t.Errorf("Verify(machine) = %v, want nil", err)
	}
}

func TestBuildInterface(t *testing.T) {
	var src registry.Source
	output := t.TempDir()
	m := manifest.Manifest{
		Version:  1,
		Resource: manifest.Resource{Type: manifest.TypeInterface, Name: "crucible/postgres-interface", Version: "1.0.0"},
		Config:   &manifest.Interface{},
	}
	if _, err := Build(context.Background(), m, src, "", "", output); err != nil {
		t.Fatalf("Build(interface) = %v, want nil", err)
	}
	if err := Verify(output, manifest.TypeInterface); err != nil {
		t.Errorf("Verify(interface) = %v, want nil", err)
	}
}

func TestBuildMachineMissingFile(t *testing.T) {
	var src registry.Source
	if _, err := Build(context.Background(), machineManifest(), src, "", "", t.TempDir()); !errors.Is(err, ErrBuildOutputNotFound) {
		t.Fatalf("Build(machine) = %v, want ErrBuildOutputNotFound", err)
	}
}
