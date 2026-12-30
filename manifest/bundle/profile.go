package bundle

import "github.com/cruciblehq/crux/crex"

// A container's profile, or what it may do beyond its baseline.
//
// The agent defines each profile and the relaxations it holds, so whoever
// names one names the work, never a capability, a mount, or a network. crux
// names the profile of every container it asks for: the profile of each
// worker in a plan, and of each container it creates for a build. A container
// gets exactly one profile, and nothing beyond its baseline that the profile
// does not hold.
type Profile string

// Profiles the agent defines.
const (
	ProfileNone   Profile = ""       // Nothing beyond the baseline, so the container cannot start.
	ProfileBuild  Profile = "build"  // The work of a recipe's steps, such as installing packages as root.
	ProfileWorker Profile = "worker" // The work of a worker, which serves and reaches the services it is bound to.
)

// Returns the profile as its name.
func (p Profile) String() string {
	return string(p)
}

// Checks that the agent defines p.
//
// Fails with [ErrInvalidProfile].
func (p Profile) Validate() error {
	switch p {
	case ProfileNone, ProfileBuild, ProfileWorker:
		return nil
	}
	return crex.Fail(ErrInvalidProfile).
		Reason("profile %q is not one the agent defines", p).
		Err()
}
