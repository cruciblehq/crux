package resource

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestBinaryRevisionNotABinary(t *testing.T) {
	path := filepath.Join(t.TempDir(), "text")
	if err := os.WriteFile(path, []byte("not a binary"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, _, err := binaryRevision(path); !errors.Is(err, ErrInvalidAgentBinary) {
		t.Errorf("binaryRevision() = %v, want %v", err, ErrInvalidAgentBinary)
	}
}

func TestBinaryRevisionUnstamped(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	// go test builds without version control stamps.
	if _, _, err := binaryRevision(exe); !errors.Is(err, ErrInvalidAgentBinary) {
		t.Errorf("binaryRevision() = %v, want %v", err, ErrInvalidAgentBinary)
	}
}
