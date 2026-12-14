//go:build !windows

package file

import "testing"

func TestDiskUsage(t *testing.T) {
	got, err := DiskUsage(t.TempDir())
	if err != nil {
		t.Fatalf("DiskUsage() = %v, want nil", err)
	}
	if got < 0 || got > 1 {
		t.Errorf("DiskUsage() = %v, want a fraction from 0 to 1", got)
	}
}

func TestDiskUsageMissingPath(t *testing.T) {
	if _, err := DiskUsage("/does/not/exist"); err == nil {
		t.Error("DiskUsage() = nil, want an error")
	}
}
