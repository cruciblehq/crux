package cgroup

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/cruciblehq/crux/utils/crex"
	"github.com/cruciblehq/crux/utils/file"
)

// Mount point of the cgroup v2 hierarchy.
const Root = "/sys/fs/cgroup"

// Name of the cgroup of a worker's companion, below the cgroup of the worker.
const companion = "companion"

// Description of errors from [Remove].
const descRemove = "cannot remove cgroup"

// Returns the cgroup of the containers in containerd namespace ns.
func Namespace(ns string) string {
	return path.Join("/", ns)
}

// Returns the cgroup of slice of the blueprint whose containerd namespace is
// ns.
func Slice(ns, slice string) string {
	return path.Join(Namespace(ns), slice)
}

// Returns the cgroup of worker of replica, which runs in the slice with cgroup
// slice.
func Worker(slice, replica, worker string) string {
	return path.Join(slice, replica, worker)
}

// Returns the cgroup of the container with ID id of the worker with cgroup
// worker.
func Container(worker, id string) string {
	return path.Join(worker, id)
}

// Returns the cgroup of the companion of the worker with cgroup worker.
func Companion(worker string) string {
	return path.Join(worker, companion)
}

// Whether cgroup is in a container of the worker with cgroup worker: below the
// worker's cgroup and outside the cgroup of its companion.
func InContainer(worker, cgroup string) bool {
	c := Companion(worker)
	return isBelow(cgroup, worker) && cgroup != c && !isBelow(cgroup, c)
}

// Whether cgroup is below the cgroup parent.
func isBelow(cgroup, parent string) bool {
	return strings.HasPrefix(cgroup, fmt.Sprintf("%s/", parent))
}

// Creates cgroup, and the cgroups above it that are missing.
func Create(cgroup string) error {
	if err := os.MkdirAll(filepath.Join(Root, cgroup), file.DefaultDirMode); err != nil {
		return crex.From(crex.Explain(err)).
			Description("cannot create cgroup").
			Reason("the cgroup %s could not be created", cgroup).
			Err()
	}
	return nil
}

// Removes cgroup and every cgroup below it. A missing cgroup is not an error,
// and a cgroup that still has processes cannot be removed.
func Remove(cgroup string) error {
	return removeDir(filepath.Join(Root, cgroup))
}

// Removes the cgroup directory dir from the bottom up, since a cgroup
// directory goes away with its interface files but not with child cgroups.
func removeDir(dir string) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return crex.From(crex.Explain(err)).
			Description(descRemove).
			Reason("the cgroup %s could not be read", dir).
			Err()
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if err := removeDir(filepath.Join(dir, e.Name())); err != nil {
			return err
		}
	}
	if err := os.Remove(dir); err != nil && !errors.Is(err, os.ErrNotExist) {
		return crex.From(crex.Explain(err)).
			Description(descRemove).
			Reason("the cgroup %s could not be removed", dir).
			Err()
	}
	return nil
}
