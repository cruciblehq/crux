package workload

import (
	"path"

	"github.com/cruciblehq/crux/spec/workload"
	"github.com/cruciblehq/crux/utils/codec"
	"github.com/cruciblehq/crux/utils/crex"
)

// Format of the messages on the channel between the agent and a companion.
const channelFormat = codec.JSON

// The worker a companion serves, which the agent sends it over their channel.
type assignment struct {
	Identity workload.Identity `codec:"identity"` // Identity of the worker.
	Cgroup   string            `codec:"cgroup"`   // Cgroup of the worker, as a path from the root of the cgroup hierarchy.
}

// Checks that the identity is valid, and that the cgroup is a clean path below
// the root of the cgroup hierarchy.
func (a assignment) Validate() error {
	if err := a.Identity.Validate(); err != nil {
		return crex.Wrap(ErrInvalidAssignment, err)
	}
	if !path.IsAbs(a.Cgroup) || path.Clean(a.Cgroup) != a.Cgroup || a.Cgroup == "/" {
		return crex.Newf(ErrInvalidAssignment, "cgroup %q is not a clean path below the root of the cgroup hierarchy", a.Cgroup)
	}
	return nil
}
