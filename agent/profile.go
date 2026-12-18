package agent

import "github.com/cruciblehq/crux/crex"

// Profile of a container, which relaxes its baseline for one kind of work.
//
// The agent defines each profile and what it grants, so a request names the
// work, never a capability, a mount, or a network. A container with no
// profile gets the baseline and the relaxations every container gets.
type Profile string

// Profiles the agent defines.
const (
	ProfileNone  Profile = ""      // No grants beyond what every container gets.
	ProfileBuild Profile = "build" // The work of a recipe's steps, such as installing packages as root.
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
	case ProfileNone, ProfileBuild:
		return nil
	}
	return crex.Fail(ErrInvalidProfile).
		Reason("profile %q is not one the agent defines", p).
		Err()
}
