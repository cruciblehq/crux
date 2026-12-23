package manifest

import (
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/reference"
)

// Defines an interface resource.
//
// Interfaces describe the expectations over an API. Services can declare they
// implement an interface or a dependency on an interface rather than a service.
// An interface names the ports its implementation implementations serve, which
// a service that implements it gets without declaring them.
type Interface struct {
	Ingress Ingress `codec:"ingress,omitempty"` // Ports every implementation serves.
}

// Validates the interface configuration.
//
// The ingress must be valid ([Ingress.Validate]).
func (i *Interface) Validate() error {
	return i.Ingress.Validate()
}

// Whether the given implementation reference satisfies the required interface.
//
// Both must name the same interface. Returns an error when either reference
// is invalid or has no version, or when the implementation version is not
// exact.
func InterfaceReferenceMatches(requirement, implementation string) (bool, error) {
	reqRef, err := reference.Parse(requirement, string(TypeInterface))
	if err != nil {
		return false, crex.Wrap(ErrInvalidRef, err)
	}
	implRef, err := reference.Parse(implementation, string(TypeInterface))
	if err != nil {
		return false, crex.Wrap(ErrInvalidRef, err)
	}

	if reqRef.Identifier.Path() != implRef.Identifier.Path() {
		return false, nil
	}
	if reqRef.Version() == nil || implRef.Version() == nil {
		return false, crex.Newf(ErrInvalidRef, "interface references %q and %q must both have a version", requirement, implementation)
	}

	implVersion, ok := implRef.Version().ExactVersion()
	if !ok {
		return false, crex.Newf(ErrInvalidRef, "interface implementation %q must name an exact version", implementation)
	}

	return reqRef.Version().MatchesVersion(implVersion)
}
