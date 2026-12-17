package main

import (
	"path/filepath"
	"testing"

	"github.com/adrg/xdg"
)

func TestDirs(t *testing.T) {
	tests := []struct {
		name string
		got  string
		want string
	}{
		{"localDataDir", localDataDir(), filepath.Join(xdg.DataHome, "crux", "local")},
		{"localCacheDir", localCacheDir(), filepath.Join(xdg.CacheHome, "crux", "local")},
		{"registryDir", registryDir(), filepath.Join(xdg.CacheHome, "crux", "registry")},
		{"trustDir", trustDir(), filepath.Join(xdg.DataHome, "crux", "trust")},
		{"secretsDir", secretsDir(), filepath.Join(xdg.DataHome, "crux", "secrets")},
		{"reportsDir", reportsDir(), filepath.Join(xdg.DataHome, "crux", "reports")},
		{"configDir", configDir(), filepath.Join(xdg.ConfigHome, "crux")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Errorf("%s() = %q, want %q", tt.name, tt.got, tt.want)
			}
		})
	}
}
