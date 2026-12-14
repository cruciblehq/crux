package containerd

import (
	"path"

	"github.com/cruciblehq/crux/cgroup"
	"github.com/cruciblehq/crux/crex"
)

// Returns the cgroup of the containers in containerd namespace ns.
func namespaceCgroup(ns string) string {
	return path.Join("/", ns)
}

// Returns the cgroup of slice of the blueprint whose containerd namespace is
// ns.
func sliceCgroup(ns, slice string) string {
	return path.Join(namespaceCgroup(ns), slice)
}

// Returns the cgroup of worker of replica, which runs in the slice with cgroup
// parent.
func workerCgroup(parent, replica, worker string) string {
	return path.Join(parent, replica, worker)
}

// Returns the cgroup of the container with ID id of the worker with cgroup
// parent.
func containerCgroup(parent, id string) string {
	return path.Join(parent, id)
}

// Removes the cgroup of the blueprint whose containerd namespace is ns, and
// every cgroup below it.
//
// A missing cgroup is not an error. A cgroup that still has processes cannot
// be removed.
func removeNamespaceCgroup(ns string) error {
	return crex.Wrap(ErrBlueprint, cgroup.Remove(namespaceCgroup(ns)))
}
