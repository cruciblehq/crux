package manifest

import (
	"fmt"
	"strings"

	"github.com/cruciblehq/spec/reference"
	"github.com/cruciblehq/utils-go/crex"
)

// Identifies a version of a blueprint.
//
// Instances tag everything they run for a blueprint with its identifier, so
// it can be inspected and destroyed as a whole. Any change to a blueprint
// gives it a new version, so the name and the version identify what runs.
type BlueprintID struct {
	Name    string `codec:"name"`    // Name of the blueprint, as "namespace/name".
	Version string `codec:"version"` // Semantic version of the blueprint, such as "1.2.3".
}

// Validates the name and the version.
//
// The name must be "namespace/name", both labels. The version must be a
// semantic version in canonical form, such as "1.2.3" or "1.2.3-rc.1",
// without build metadata. Instances use the identifier in containerd
// namespace names, which cannot hold "+".
func (b BlueprintID) Validate() error {
	id, err := reference.ParseIdentifier(b.Name, string(TypeBlueprint))
	if err != nil {
		return crex.Wrapf(ErrInvalidBlueprintID, err, "blueprint name %q", b.Name)
	}
	if id.Namespace() == "" || !id.Registry().IsZero() || id.IsLocal() {
		return crex.Newf(ErrInvalidBlueprintID, "blueprint name %q must be namespace/name", b.Name)
	}
	v, err := reference.ParseVersion(b.Version)
	if err != nil {
		return crex.Newf(ErrInvalidBlueprintID, "version %q of blueprint %q is not a semantic version", b.Version, b.Name)
	}
	if v.Build != "" {
		return crex.Newf(ErrInvalidBlueprintID, "version %q of blueprint %q must not have build metadata", b.Version, b.Name)
	}
	if v.String() != b.Version {
		return crex.Newf(ErrInvalidBlueprintID, "version %q of blueprint %q must be written as %q", b.Version, b.Name, v.String())
	}
	return nil
}

// Returns the namespace, the name, and the version joined by dots, such as
// "acme.shop.1.2.3".
//
// Labels have no dots, so the first two dots separate the namespace, the
// name, and the version.
func (b BlueprintID) String() string {
	return fmt.Sprintf("%s.%s", strings.Replace(b.Name, "/", ".", 1), b.Version)
}

// Compares b with o for sorting.
//
// Orders by name, then by semantic version, so "acme.shop.1.2.0" comes before
// "acme.shop.1.10.0". Prereleases with different identifiers, such as "alpha"
// and "beta", are ordered by their text. A version that does not parse is
// compared by its text, after every version that does. Returns -1, 0, or 1.
func (b BlueprintID) Compare(o BlueprintID) int {
	if n := strings.Compare(b.Name, o.Name); n != 0 {
		return n
	}
	x, errX := reference.ParseVersion(b.Version)
	y, errY := reference.ParseVersion(o.Version)
	switch {
	case errX != nil && errY != nil:
		return strings.Compare(b.Version, o.Version)
	case errX != nil:
		return 1
	case errY != nil:
		return -1
	}
	if n, ok := x.Compare(y); ok {
		return n
	}
	return strings.Compare(x.Prerelease, y.Prerelease)
}
