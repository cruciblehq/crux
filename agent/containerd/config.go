package containerd

import (
	"path/filepath"

	"github.com/cruciblehq/crux/crex"
)

// Defaults of [Config] on an instance.
const (
	DefaultContainerdSocket = "/run/containerd/containerd.sock" // Socket containerd serves on.
	DefaultNamespace        = "crux"                            // Containerd namespace for images and the containers created with [Agent.CreateContainer].
)

// Subdirectory of the agent's runtime directory that holds each worker run's
// network namespace.
const netnsDirName = "netns"

// Settings of an [Agent].
type Config struct {

	// Socket containerd serves on, usually [DefaultContainerdSocket].
	ContainerdSocket string

	// Containerd namespace for images and the containers created with
	// [Agent.CreateContainer], usually [DefaultNamespace].
	Namespace string

	// Directory of the agent's persistent files: each blueprint's record
	// and the archives of pulled services.
	StateDir string

	// Directory of the agent's files that end with the instance, such as
	// each worker run's network namespace. It should be in memory.
	RuntimeDir string

	// Whether services may be local resources. An agent that serves untrusted
	// clients refuses them, so no request can make it read its own files.
	LocalResources bool
}

// Checks that every directory and socket of c is a clean absolute path, and
// that c names a namespace.
//
// Fails with [ErrInvalidConfig].
func (c Config) Validate() error {
	paths := []struct {
		role string
		path string
	}{
		{"containerd socket", c.ContainerdSocket},
		{"state directory", c.StateDir},
		{"runtime directory", c.RuntimeDir},
	}
	for _, p := range paths {
		if err := checkPath(p.role, p.path); err != nil {
			return err
		}
	}
	if c.Namespace == "" {
		return crex.Fail(ErrInvalidConfig).
			Reason("the config names no namespace").
			Err()
	}
	return nil
}

// Fails with [ErrInvalidConfig] when path, which plays role,
// is not a clean absolute path.
func checkPath(role, path string) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return crex.Fail(ErrInvalidConfig).
			Reason("the %s %q is not a clean absolute path", crex.Safe(role), path).
			Err()
	}
	return nil
}
