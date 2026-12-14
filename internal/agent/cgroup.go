package agent

import (
	"github.com/cruciblehq/crux/cruxd/cgroup"
	"github.com/cruciblehq/crux/utils/crex"
)

// Removes the cgroup of the blueprint whose containerd namespace is ns, and
// every cgroup below it.
//
// A missing cgroup is not an error. A cgroup that still has processes cannot
// be removed.
func removeNamespaceCgroup(ns string) error {
	return crex.Wrap(ErrBlueprint, cgroup.Remove(cgroup.Namespace(ns)))
}
