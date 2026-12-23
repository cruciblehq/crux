package reference

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/cruciblehq/crux/crex"
)

// Represents a parsed semantic version.
type Version struct {
	Major      int    // Major version number.
	Minor      int    // Minor version number.
	Patch      int    // Patch version number.
	Prerelease string // Prerelease in the form "identifier.number", or empty.
	Build      string // Build metadata, or empty.
}

var (

	// Prerelease: identifier.number (e.g., "alpha.1", "beta.2", "rc.3").
	// Identifier must start with a letter and contain only alphanumerics.
	// Number must be zero or a positive integer without leading zeros.
	prereleasePattern = regexp.MustCompile(`^([a-zA-Z][a-zA-Z0-9]*)\.([0-9]|[1-9][0-9]+)$`)

	// Build: alphanumeric and hyphens, dot-separated.
	buildPattern = regexp.MustCompile(`^[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*$`)
)

// Rule of prereleases, for error messages.
const prereleaseRule = "an identifier and a number separated by a dot, such as alpha.1"

// Number of dot-separated numbers in a version: major, minor, and patch.
const versionComponents = 3

// Parses a semantic version string.
//
// Versions must include major, minor, and patch components with optional "v"
// or "V" prefix. Prereleases must follow the format "identifier.number"
// (e.g., "alpha.1", "beta.2", "rc.3"). Surrounding spaces are ignored. Build
// metadata after "+" is kept in Build. Use [Version.String] for the identity.
func ParseVersion(version string) (*Version, error) {
	s := strings.TrimSpace(version)
	s = strings.TrimPrefix(s, "v")
	s = strings.TrimPrefix(s, "V")

	s, build, hasBuild := strings.Cut(s, "+")
	if hasBuild && build == "" {
		return nil, crex.Newf(ErrInvalidVersion, "version %q has a plus sign but no build metadata", version)
	}
	s, prerelease, hasPrerelease := strings.Cut(s, "-")
	if hasPrerelease && prerelease == "" {
		return nil, crex.Newf(ErrInvalidVersion, "version %q has a hyphen but no prerelease", version)
	}

	v := &Version{
		Prerelease: prerelease,
		Build:      build,
	}
	if err := v.parseAllNumbers(s, version); err != nil {
		return nil, err
	}
	if err := v.Validate(); err != nil {
		return nil, err
	}
	return v, nil
}

// Sets the major, minor, and patch numbers of v from s, the part of version
// written as major.minor.patch.
func (v *Version) parseAllNumbers(s, version string) error {
	parts := strings.Split(s, ".")
	if len(parts) != versionComponents {
		return crex.Newf(ErrInvalidVersion, "version %q is not three numbers in the form major.minor.patch", version)
	}

	var err error
	if v.Major, err = strconv.Atoi(parts[0]); err != nil {
		return crex.Newf(ErrInvalidVersion, "major version %q in %q is not a number", parts[0], version)
	}

	if v.Minor, err = strconv.Atoi(parts[1]); err != nil {
		return crex.Newf(ErrInvalidVersion, "minor version %q in %q is not a number", parts[1], version)
	}

	if v.Patch, err = strconv.Atoi(parts[2]); err != nil {
		return crex.Newf(ErrInvalidVersion, "patch version %q in %q is not a number", parts[2], version)
	}
	return nil
}

// Validates the version numbers, prerelease and build metadata.
//
// The numbers must not be negative. The prerelease and build metadata may be
// empty, and must follow their formats when set.
func (v *Version) Validate() error {
	switch {
	case v.Major < 0:
		return crex.Newf(ErrInvalidVersion, "major version %d is negative", v.Major)
	case v.Minor < 0:
		return crex.Newf(ErrInvalidVersion, "minor version %d is negative", v.Minor)
	case v.Patch < 0:
		return crex.Newf(ErrInvalidVersion, "patch version %d is negative", v.Patch)
	case v.Prerelease != "" && !prereleasePattern.MatchString(v.Prerelease):
		return crex.Newf(ErrInvalidVersion, "prerelease %q must be %s", v.Prerelease, prereleaseRule)
	case v.Build != "" && !buildPattern.MatchString(v.Build):
		return crex.Newf(ErrInvalidVersion, "build metadata %q must be letters, digits, and hyphens in parts separated by dots", v.Build)
	}
	return nil
}

// Returns the constraint that only v satisfies, as "=MAJOR.MINOR.PATCH" with
// v's prerelease.
func (v *Version) Constraint() *VersionConstraint {
	exact := constraint{
		operator:   opEqual,
		major:      v.Major,
		minor:      v.Minor,
		patch:      v.Patch,
		minorSet:   true,
		patchSet:   true,
		prerelease: v.Prerelease,
	}
	return &VersionConstraint{
		constraints: []constraintGroup{
			{constraints: []constraint{exact}},
		},
	}
}

// Returns the canonical form, which is the version's identity.
//
// The form is "MAJOR.MINOR.PATCH[-PRERELEASE]", such as "1.2.3" or
// "1.2.3-alpha.1", with no "v" prefix and no spaces. Build metadata is kept
// in Build but is not part of the identity, so versions that differ only in
// build metadata are the same version. Programs that key on a version use
// this form, never the text it was parsed from.
func (v *Version) String() string {
	var sb strings.Builder
	sb.WriteString(strconv.Itoa(v.Major))
	sb.WriteString(".")
	sb.WriteString(strconv.Itoa(v.Minor))
	sb.WriteString(".")
	sb.WriteString(strconv.Itoa(v.Patch))
	if v.Prerelease != "" {
		sb.WriteString("-")
		sb.WriteString(v.Prerelease)
	}
	return sb.String()
}

// Whether this is a prerelease version.
func (v *Version) IsPrerelease() bool {
	return v.Prerelease != ""
}

// Compares two versions.
//
// Returns -1 if v < other, 0 if v == other, 1 if v > other. The second return
// value indicates whether the comparison is valid.
//
// Comparison is invalid when both versions have different prerelease
// identifiers (e.g., "alpha" vs "beta"). Versions with the same identifier
// are compared by their prerelease number (e.g., "alpha.1" < "alpha.2").
//
// A stable version is always greater than a prerelease of the same
// major.minor.patch (e.g., "1.0.0" > "1.0.0-alpha.1").
//
// Build metadata is ignored, so versions that differ only in build metadata
// compare equal.
func (v *Version) Compare(other *Version) (int, bool) {
	if c := compareInt(v.Major, other.Major); c != 0 {
		return c, true
	}
	if c := compareInt(v.Minor, other.Minor); c != 0 {
		return c, true
	}
	if c := compareInt(v.Patch, other.Patch); c != 0 {
		return c, true
	}

	return comparePrerelease(v.Prerelease, other.Prerelease)
}

// Compares two integers.
func compareInt(a, b int) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

// Compares prerelease strings.
//
// Returns (comparison, valid). Valid is false when prereleases have different
// identifiers (e.g., "alpha" vs "beta").
//
// Stable (no prerelease) is always greater than prerelease.
func comparePrerelease(a, b string) (int, bool) {
	if a == "" && b == "" {
		return 0, true
	}
	if a == "" {
		return 1, true // stable > prerelease
	}
	if b == "" {
		return -1, true // prerelease < stable
	}

	aID, aNum := splitPrerelease(a)
	bID, bNum := splitPrerelease(b)

	if aID != bID {
		return 0, false
	}

	return compareInt(aNum, bNum), true
}

// Splits a validated prerelease into identifier and number.
//
// Assumes the prerelease has been validated by prereleasePattern.
//
// Note: these fields are not stored separately in Version to avoid direct
// comparisons, which could be tempting but incorrect.
func splitPrerelease(prerelease string) (string, int) {
	idx := strings.LastIndex(prerelease, ".")
	id := prerelease[:idx]
	num, _ := strconv.Atoi(prerelease[idx+1:])
	return id, num
}
