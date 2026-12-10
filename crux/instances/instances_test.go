package instances

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/cruciblehq/crux/utils/file"
)

func TestCreate(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "instances")

	r, err := Create(dir, "crux")
	if err != nil {
		t.Fatalf("Create() = %v, want nil", err)
	}
	if err := r.ID.Validate(); err != nil {
		t.Errorf("ID.Validate() = %v, want nil", err)
	}
	if r.Enrolled() {
		t.Error("Enrolled() = true, want false")
	}
	info, err := os.Stat(filepath.Join(dir, "crux.json"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != file.OwnerFileMode {
		t.Errorf("mode = %v, want %v", info.Mode().Perm(), file.OwnerFileMode)
	}
}

func TestCreateExists(t *testing.T) {
	dir := t.TempDir()
	if _, err := Create(dir, "crux"); err != nil {
		t.Fatal(err)
	}

	if _, err := Create(dir, "crux"); !errors.Is(err, ErrRecordExists) {
		t.Errorf("Create() = %v, want %v", err, ErrRecordExists)
	}
}

func TestRead(t *testing.T) {
	dir := t.TempDir()
	r, err := Create(dir, "crux")
	if err != nil {
		t.Fatal(err)
	}

	got, err := Read(dir, "crux")
	if err != nil {
		t.Fatalf("Read() = %v, want nil", err)
	}
	if got.ID != r.ID || string(got.Token) != string(r.Token) {
		t.Errorf("Read() = %+v, want %+v", got, r)
	}
}

func TestReadNotFound(t *testing.T) {
	if _, err := Read(t.TempDir(), "crux"); !errors.Is(err, ErrRecordNotFound) {
		t.Errorf("Read() = %v, want %v", err, ErrRecordNotFound)
	}
}

func TestReadInvalid(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "crux.json"), []byte(`{"id":"bad"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := Read(dir, "crux"); !errors.Is(err, ErrInvalidRecord) {
		t.Errorf("Read() = %v, want %v", err, ErrInvalidRecord)
	}
}

func TestUpdate(t *testing.T) {
	dir := t.TempDir()
	r, err := Create(dir, "crux")
	if err != nil {
		t.Fatal(err)
	}
	r.Token = nil

	if err := Update(dir, "crux", r); err != nil {
		t.Fatalf("Update() = %v, want nil", err)
	}
	got, err := Read(dir, "crux")
	if err != nil {
		t.Fatal(err)
	}
	if !got.Enrolled() {
		t.Error("Enrolled() = false, want true")
	}
}

func TestUpdateNotFound(t *testing.T) {
	if err := Update(t.TempDir(), "crux", Record{}); !errors.Is(err, ErrRecordNotFound) {
		t.Errorf("Update() = %v, want %v", err, ErrRecordNotFound)
	}
}

func TestRemove(t *testing.T) {
	dir := t.TempDir()
	if _, err := Create(dir, "crux"); err != nil {
		t.Fatal(err)
	}

	if err := Remove(dir, "crux"); err != nil {
		t.Fatalf("Remove() = %v, want nil", err)
	}
	if _, err := Read(dir, "crux"); !errors.Is(err, ErrRecordNotFound) {
		t.Errorf("Read() after Remove = %v, want %v", err, ErrRecordNotFound)
	}
}

func TestRemoveNotFound(t *testing.T) {
	if err := Remove(t.TempDir(), "crux"); !errors.Is(err, ErrRecordNotFound) {
		t.Errorf("Remove() = %v, want %v", err, ErrRecordNotFound)
	}
}
