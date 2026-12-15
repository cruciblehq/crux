package control

import (
	"fmt"
	"strings"

	"github.com/cruciblehq/crux/cgroup"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/worker"
)

// The worker a server serves, which the agent sends over their control connection.
type Assignment struct {
	Identity worker.Identity `codec:"identity"` // Identity of the worker.
	Cgroup   string          `codec:"cgroup"`   // Cgroup of the worker, as a path from the root of the cgroup hierarchy.
}

// Checks that the identity is valid, and that the cgroup is a clean path below
// the root of the cgroup hierarchy ([cgroup.Validate]).
func (a Assignment) Validate() error {
	if err := a.Identity.Validate(); err != nil {
		return crex.Wrap(ErrInvalidAssignment, err)
	}
	if err := cgroup.Validate(a.Cgroup); err != nil {
		return crex.Wrap(ErrInvalidAssignment, err)
	}
	return nil
}

// Whether a process in cgroup runs in a container of the worker: below the
// cgroup of the worker, and outside the cgroup of its server ([ServerCgroup]).
func (a Assignment) Admits(cgroup string) bool {
	s := ServerCgroup(a.Cgroup)
	return isBelow(cgroup, a.Cgroup) && cgroup != s && !isBelow(cgroup, s)
}

// Whether cgroup is below the cgroup parent.
func isBelow(cgroup, parent string) bool {
	return strings.HasPrefix(cgroup, fmt.Sprintf("%s/", parent))
}
