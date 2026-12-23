package archive

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestValidateAndJoinPath(t *testing.T) {
	dest := t.TempDir()
	got, err := validateAndJoinPath(dest, "./a/b/")
	if err != nil {
		t.Fatalf("validateAndJoinPath() = %v, want nil", err)
	}
	if want := filepath.Join(dest, "a", "b"); got != want {
		t.Errorf("validateAndJoinPath() = %q, want %q", got, want)
	}
}

func TestValidateAndJoinPathRoot(t *testing.T) {
	got, err := validateAndJoinPath(t.TempDir(), "./")
	if err != nil || got != "" {
		t.Errorf("validateAndJoinPath() = %q, %v, want \"\", nil", got, err)
	}
}

func TestValidateAndJoinPathTraversal(t *testing.T) {
	if _, err := validateAndJoinPath(t.TempDir(), "a/../../x"); !errors.Is(err, ErrInvalidPath) {
		t.Errorf("validateAndJoinPath() = %v, want %v", err, ErrInvalidPath)
	}
}

func TestValidateAndJoinPathAbsolute(t *testing.T) {
	if _, err := validateAndJoinPath(t.TempDir(), "/etc/passwd"); !errors.Is(err, ErrInvalidPath) {
		t.Errorf("validateAndJoinPath() = %v, want %v", err, ErrInvalidPath)
	}
}

func TestValidateSymlinkInside(t *testing.T) {
	dest := t.TempDir()
	if err := validateSymlink(dest, filepath.Join(dest, "a", "link"), "../b"); err != nil {
		t.Errorf("validateSymlink() = %v, want nil", err)
	}
}

func TestValidateSymlinkToDestination(t *testing.T) {
	dest := t.TempDir()
	if err := validateSymlink(dest, filepath.Join(dest, "a", "link"), ".."); err != nil {
		t.Errorf("validateSymlink() = %v, want nil", err)
	}
}

func TestValidateSymlinkEscape(t *testing.T) {
	dest := t.TempDir()
	if err := validateSymlink(dest, filepath.Join(dest, "link"), "../x"); !errors.Is(err, ErrInvalidPath) {
		t.Errorf("validateSymlink() = %v, want %v", err, ErrInvalidPath)
	}
}

func TestValidateSymlinkAbsoluteOutside(t *testing.T) {
	dest := t.TempDir()
	if err := validateSymlink(dest, filepath.Join(dest, "link"), t.TempDir()); !errors.Is(err, ErrInvalidPath) {
		t.Errorf("validateSymlink() = %v, want %v", err, ErrInvalidPath)
	}
}

func TestValidateHardlink(t *testing.T) {
	dest := t.TempDir()
	got, err := validateHardlink(dest, "a/file")
	if err != nil {
		t.Fatalf("validateHardlink() = %v, want nil", err)
	}
	if want := filepath.Join(dest, "a", "file"); got != want {
		t.Errorf("validateHardlink() = %q, want %q", got, want)
	}
}

func TestValidateHardlinkDestination(t *testing.T) {
	if _, err := validateHardlink(t.TempDir(), "./"); !errors.Is(err, ErrInvalidPath) {
		t.Errorf("validateHardlink() = %v, want %v", err, ErrInvalidPath)
	}
}

func TestValidateHardlinkTraversal(t *testing.T) {
	if _, err := validateHardlink(t.TempDir(), "../file"); !errors.Is(err, ErrInvalidPath) {
		t.Errorf("validateHardlink() = %v, want %v", err, ErrInvalidPath)
	}
}

func TestValidateHardlinkThroughSymlinkOutside(t *testing.T) {
	dest := t.TempDir()
	if err := os.Symlink(t.TempDir(), filepath.Join(dest, "out")); err != nil {
		t.Fatal(err)
	}
	if _, err := validateHardlink(dest, "out/file"); !errors.Is(err, ErrInvalidPath) {
		t.Errorf("validateHardlink() = %v, want %v", err, ErrInvalidPath)
	}
}

func TestValidateAllPathComponentsMissing(t *testing.T) {
	dest := t.TempDir()
	if err := validateAllPathComponents(dest, filepath.Join(dest, "a", "b")); err != nil {
		t.Errorf("validateAllPathComponents() = %v, want nil", err)
	}
}

func TestValidateAllPathComponentsSymlinkInside(t *testing.T) {
	dest := t.TempDir()
	if err := os.Mkdir(filepath.Join(dest, "real"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real", filepath.Join(dest, "link")); err != nil {
		t.Fatal(err)
	}
	if err := validateAllPathComponents(dest, filepath.Join(dest, "link", "a")); err != nil {
		t.Errorf("validateAllPathComponents() = %v, want nil", err)
	}
}

func TestValidateAllPathComponentsSymlinkOutside(t *testing.T) {
	dest := t.TempDir()
	if err := os.Symlink(t.TempDir(), filepath.Join(dest, "out")); err != nil {
		t.Fatal(err)
	}
	if err := validateAllPathComponents(dest, filepath.Join(dest, "out", "a")); !errors.Is(err, ErrInvalidPath) {
		t.Errorf("validateAllPathComponents() = %v, want %v", err, ErrInvalidPath)
	}
}

func TestValidateAllPathComponentsDanglingSymlink(t *testing.T) {
	dest := t.TempDir()
	if err := os.Symlink("missing", filepath.Join(dest, "dangling")); err != nil {
		t.Fatal(err)
	}
	if err := validateAllPathComponents(dest, filepath.Join(dest, "dangling", "a")); !errors.Is(err, ErrInvalidPath) {
		t.Errorf("validateAllPathComponents() = %v, want %v", err, ErrInvalidPath)
	}
}
