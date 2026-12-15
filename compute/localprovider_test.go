package compute

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cruciblehq/crux/compute/lima"
	"github.com/cruciblehq/crux/xos"
)

func testLocalProvider(t *testing.T) *localProvider {
	t.Helper()
	root := t.TempDir()
	p, err := NewLocalProvider(filepath.Join(root, "lima"), filepath.Join(root, "vm"), filepath.Join(root, "tmp"))
	if err != nil {
		t.Fatal(err)
	}
	return p.(*localProvider)
}

func TestNewLocalProviderRelativeTempDir(t *testing.T) {
	root := t.TempDir()
	if _, err := NewLocalProvider(filepath.Join(root, "lima"), filepath.Join(root, "vm"), "tmp"); !errors.Is(err, ErrInvalidDirectory) {
		t.Errorf("NewLocalProvider() = %v, want %v", err, ErrInvalidDirectory)
	}
}

func TestNewLocalProviderRelativeLimaDir(t *testing.T) {
	root := t.TempDir()
	if _, err := NewLocalProvider("lima", filepath.Join(root, "vm"), filepath.Join(root, "tmp")); !errors.Is(err, ErrInvalidDirectory) {
		t.Errorf("NewLocalProvider() = %v, want %v", err, ErrInvalidDirectory)
	}
}

func TestDefaultLocalInstanceID(t *testing.T) {
	if got := DefaultLocalInstanceID(); got != localInstanceName {
		t.Fatalf("DefaultLocalInstanceID() = %q, want %q", got, localInstanceName)
	}
}

func TestLimaStateToState(t *testing.T) {
	if got, want := limaStateToState(lima.StateStarted), StateStarted; got != want {
		t.Fatalf("limaStateToState() = %v, want %v", got, want)
	}
	if got, want := limaStateToState(lima.StateStopped), StateStopped; got != want {
		t.Fatalf("limaStateToState() = %v, want %v", got, want)
	}
	if got, want := limaStateToState(lima.StateNotCreated), StateNotCreated; got != want {
		t.Fatalf("limaStateToState() = %v, want %v", got, want)
	}
}

func TestCreateTemp(t *testing.T) {
	p := testLocalProvider(t)
	dir := p.tempDir
	f, err := p.createTemp("x-*")
	if err != nil {
		t.Fatalf("createTemp() error = %v", err)
	}
	defer f.Close()
	if filepath.Dir(f.Name()) != dir {
		t.Errorf("createTemp() file = %q, want it in %q", f.Name(), dir)
	}
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if info.Mode().Perm() != xos.OwnerDirMode {
		t.Errorf("temp dir mode = %v, want %v", info.Mode().Perm(), xos.OwnerDirMode)
	}
}

func TestImportMachineImageFromReader(t *testing.T) {
	p := testLocalProvider(t)
	dir := p.tempDir

	id, err := p.ImportMachineImage(context.Background(), bytes.NewReader([]byte("disk")))
	if err != nil {
		t.Fatalf("ImportMachineImage() error = %v", err)
	}
	if !strings.HasPrefix(id, dir) {
		t.Errorf("ImportMachineImage() id = %q, want it in %q", id, dir)
	}
	data, err := os.ReadFile(id)
	if err != nil {
		t.Fatalf("read imported image: %v", err)
	}
	if string(data) != "disk" {
		t.Errorf("imported image = %q, want %q", data, "disk")
	}

	if err := p.RemoveMachineImage(context.Background(), id); err != nil {
		t.Fatalf("RemoveMachineImage() error = %v", err)
	}
	if _, err := os.Stat(id); !os.IsNotExist(err) {
		t.Errorf("imported image still exists after RemoveMachineImage(); stat error = %v", err)
	}
}

func TestImportMachineImageFromFile(t *testing.T) {
	p := testLocalProvider(t)
	path := filepath.Join(t.TempDir(), "machine.qcow2")
	if err := os.WriteFile(path, []byte("disk"), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	id, err := p.ImportMachineImage(context.Background(), f)
	if err != nil {
		t.Fatalf("ImportMachineImage() error = %v", err)
	}
	if id != path {
		t.Errorf("ImportMachineImage() id = %q, want %q", id, path)
	}

	if err := p.RemoveMachineImage(context.Background(), id); err != nil {
		t.Fatalf("RemoveMachineImage() error = %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("image outside the temporary directory was removed; stat error = %v", err)
	}
}
