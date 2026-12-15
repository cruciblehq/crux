package authority

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/cruciblehq/crux/xos"
)

func TestCreateRecord(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "instances")

	r, err := createRecord(dir, "crux")
	if err != nil {
		t.Fatalf("createRecord() = %v, want nil", err)
	}
	if err := r.ID.Validate(); err != nil {
		t.Errorf("ID.Validate() = %v, want nil", err)
	}
	if r.enrolled() {
		t.Error("enrolled() = true, want false")
	}
	info, err := os.Stat(filepath.Join(dir, "crux.json"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != xos.OwnerFileMode {
		t.Errorf("mode = %v, want %v", info.Mode().Perm(), xos.OwnerFileMode)
	}
}

func TestCreateRecordExists(t *testing.T) {
	dir := t.TempDir()
	if _, err := createRecord(dir, "crux"); err != nil {
		t.Fatal(err)
	}

	if _, err := createRecord(dir, "crux"); !errors.Is(err, ErrRecordExists) {
		t.Errorf("createRecord() = %v, want %v", err, ErrRecordExists)
	}
}

func TestReadRecord(t *testing.T) {
	dir := t.TempDir()
	r, err := createRecord(dir, "crux")
	if err != nil {
		t.Fatal(err)
	}

	got, err := readRecord(dir, "crux")
	if err != nil {
		t.Fatalf("readRecord() = %v, want nil", err)
	}
	if got.ID != r.ID || string(got.Token) != string(r.Token) {
		t.Errorf("readRecord() = %+v, want %+v", got, r)
	}
}

func TestReadRecordNotFound(t *testing.T) {
	if _, err := readRecord(t.TempDir(), "crux"); !errors.Is(err, ErrRecordNotFound) {
		t.Errorf("readRecord() = %v, want %v", err, ErrRecordNotFound)
	}
}

func TestReadRecordInvalid(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "crux.json"), []byte(`{"id":"bad"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := readRecord(dir, "crux"); !errors.Is(err, ErrInvalidRecord) {
		t.Errorf("readRecord() = %v, want %v", err, ErrInvalidRecord)
	}
}

func TestUpdateRecord(t *testing.T) {
	dir := t.TempDir()
	r, err := createRecord(dir, "crux")
	if err != nil {
		t.Fatal(err)
	}
	r.Token = nil

	if err := updateRecord(dir, "crux", r); err != nil {
		t.Fatalf("updateRecord() = %v, want nil", err)
	}
	got, err := readRecord(dir, "crux")
	if err != nil {
		t.Fatal(err)
	}
	if !got.enrolled() {
		t.Error("enrolled() = false, want true")
	}
}

func TestUpdateRecordNotFound(t *testing.T) {
	if err := updateRecord(t.TempDir(), "crux", record{}); !errors.Is(err, ErrRecordNotFound) {
		t.Errorf("updateRecord() = %v, want %v", err, ErrRecordNotFound)
	}
}

func TestRemoveRecord(t *testing.T) {
	dir := t.TempDir()
	if _, err := createRecord(dir, "crux"); err != nil {
		t.Fatal(err)
	}

	if err := removeRecord(dir, "crux"); err != nil {
		t.Fatalf("removeRecord() = %v, want nil", err)
	}
	if _, err := readRecord(dir, "crux"); !errors.Is(err, ErrRecordNotFound) {
		t.Errorf("readRecord() after removeRecord = %v, want %v", err, ErrRecordNotFound)
	}
}

func TestRemoveRecordNotFound(t *testing.T) {
	if err := removeRecord(t.TempDir(), "crux"); !errors.Is(err, ErrRecordNotFound) {
		t.Errorf("removeRecord() = %v, want %v", err, ErrRecordNotFound)
	}
}
