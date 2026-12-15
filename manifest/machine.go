package manifest

import (
	"regexp"

	"github.com/cruciblehq/crux/crex"
)

// A full git revision: 40 lowercase hexadecimal digits.
var revisionPattern = regexp.MustCompile(`^[0-9a-f]{40}$`)

// Holds configuration specific to machine resources.
//
// A machine resource holds, for each architecture in [MachineArchs], a disk
// image ([MachineDiskFile]). Each image has cruxd and cruxw installed, built
// from the revision Agent names, and starts cruxd when it boots.
type Machine struct {
	Agent string `codec:"agent"` // Full git revision that the cruxd and cruxw of every image are built from.
}

// Validates the machine configuration.
//
// The agent must be a full git revision.
func (m *Machine) Validate() error {
	if m.Agent == "" {
		return crex.Newf(ErrInvalidMachine, "the machine does not name the cruxd revision it ships")
	}
	if !revisionPattern.MatchString(m.Agent) {
		return crex.Newf(ErrInvalidMachine, "agent %q is not a full git revision of 40 lowercase hexadecimal digits", m.Agent)
	}
	return nil
}
