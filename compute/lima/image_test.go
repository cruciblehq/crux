package lima

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestImportMachineImageExistingFile(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "machine*.qcow2")
	if err != nil {
		t.Fatalf("create temp file: %v", err)
	}
	f.Close()

	got, err := ImportMachineImage(context.Background(), f.Name())
	if err != nil {
		t.Fatalf("ImportMachineImage() error = %v", err)
	}
	if got != f.Name() {
		t.Errorf("ImportMachineImage() = %q, want %q", got, f.Name())
	}
}

func TestImportMachineImageMissingFile(t *testing.T) {
	_, err := ImportMachineImage(context.Background(), "/nonexistent/path/machine.qcow2")
	if !errors.Is(err, ErrMachineImageNotFound) {
		t.Errorf("ImportMachineImage() error = %v, want %v", err, ErrMachineImageNotFound)
	}
}

func TestDeleteMachineImage(t *testing.T) {
	root := t.TempDir()
	stagingDir := filepath.Join(root, "staging")
	if err := os.MkdirAll(stagingDir, 0o700); err != nil {
		t.Fatalf("MkdirAll(staging): %v", err)
	}
	staged := filepath.Join(stagingDir, "image.qcow2")
	if err := os.WriteFile(staged, []byte("data"), 0o600); err != nil {
		t.Fatalf("WriteFile(staged): %v", err)
	}
	unrelated := filepath.Join(root, "outside.qcow2")
	if err := os.WriteFile(unrelated, []byte("data"), 0o600); err != nil {
		t.Fatalf("WriteFile(unrelated): %v", err)
	}

	if err := DeleteMachineImage(context.Background(), staged, stagingDir); err != nil {
		t.Fatalf("DeleteMachineImage(staged): %v", err)
	}
	if _, err := os.Stat(staged); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("staged image still exists after deletion: %v", err)
	}
	if err := DeleteMachineImage(context.Background(), unrelated, stagingDir); err != nil {
		t.Fatalf("DeleteMachineImage(unrelated): %v", err)
	}
	if _, err := os.Stat(unrelated); err != nil {
		t.Fatalf("unrelated image should remain: %v", err)
	}
}
