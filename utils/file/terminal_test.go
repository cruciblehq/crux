package file

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIsTerminalRegularFile(t *testing.T) {
	f, err := os.Create(filepath.Join(t.TempDir(), "file"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	if IsTerminal(f) {
		t.Error("IsTerminal() = true, want false")
	}
}

func TestIsTerminalClosedFile(t *testing.T) {
	f, err := os.Create(filepath.Join(t.TempDir(), "file"))
	if err != nil {
		t.Fatal(err)
	}
	f.Close()

	if IsTerminal(f) {
		t.Error("IsTerminal() = true, want false")
	}
}

func TestIsTerminalNullDevice(t *testing.T) {
	f, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	// The null device is a character device, but not a terminal.
	if IsTerminal(f) {
		t.Error("IsTerminal() = true, want false")
	}
}
