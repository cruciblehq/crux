package lima

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestNew(t *testing.T) {
	root := t.TempDir()
	v, err := New(filepath.Join(root, "lima"), filepath.Join(root, "vm"))
	if err != nil {
		t.Fatalf("New() = %v, want nil", err)
	}
	if v.dir != filepath.Join(root, "lima") || v.home != filepath.Join(root, "vm") {
		t.Errorf("New() = %+v, want the given directories", v)
	}
}

func TestNewRelativeDir(t *testing.T) {
	if _, err := New("lima", t.TempDir()); !errors.Is(err, ErrInvalidDirectory) {
		t.Errorf("New() = %v, want %v", err, ErrInvalidDirectory)
	}
}

func TestNewRelativeHome(t *testing.T) {
	if _, err := New(t.TempDir(), "vm"); !errors.Is(err, ErrInvalidDirectory) {
		t.Errorf("New() = %v, want %v", err, ErrInvalidDirectory)
	}
}
