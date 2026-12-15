package resource

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/cruciblehq/crux/manifest"
)

func TestBuildDir(t *testing.T) {
	if got, want := BuildDir("proj"), filepath.Join("proj", "build"); got != want {
		t.Errorf("BuildDir() = %q, want %q", got, want)
	}
}

func TestPackagePath(t *testing.T) {
	if got, want := PackagePath("proj"), filepath.Join("proj", "dist", "package.tar.zst"); got != want {
		t.Errorf("PackagePath() = %q, want %q", got, want)
	}
}

func TestWriteManifestThenRead(t *testing.T) {
	dir := t.TempDir()
	m := machineManifest()
	if err := WriteManifest(dir, &m); err != nil {
		t.Fatalf("WriteManifest() = %v, want nil", err)
	}

	got, err := ReadManifest(dir)
	if err != nil {
		t.Fatalf("ReadManifest() = %v, want nil", err)
	}
	if got.Resource != m.Resource {
		t.Errorf("Resource = %+v, want %+v", got.Resource, m.Resource)
	}
}

func TestWriteManifestReplaces(t *testing.T) {
	dir := t.TempDir()
	m := machineManifest()
	if err := WriteManifest(dir, &m); err != nil {
		t.Fatal(err)
	}
	m.Resource.Version = "2.0.0"
	if err := WriteManifest(dir, &m); err != nil {
		t.Fatalf("WriteManifest() = %v, want nil", err)
	}

	got, err := ReadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got.Resource.Version != "2.0.0" {
		t.Errorf("Version = %q, want %q", got.Resource.Version, "2.0.0")
	}
}

func TestReadManifestNotFound(t *testing.T) {
	if _, err := ReadManifest(t.TempDir()); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("ReadManifest() = %v, want %v", err, fs.ErrNotExist)
	}
}

func TestReadManifestMalformed(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, manifest.ManifestFile), []byte("version: ["), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := ReadManifest(dir); !errors.Is(err, manifest.ErrInvalidManifest) {
		t.Errorf("ReadManifest() = %v, want %v", err, manifest.ErrInvalidManifest)
	}
}
